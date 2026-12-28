import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/returns/data/rest_returns_repository.dart';
import 'package:mobile_app/features/returns/data/return_intake_store.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/return_lookup_cubit.dart';
import 'package:mobile_app/features/returns/presentation/returns_cubit.dart';

import '../../support/fake_api.dart';

const _order = 'aaaaaaaa-2222-4222-8222-222222222222';
const _case = '44444444-4444-4444-8444-444444444444';
const _pending = '55555555-5555-4555-8555-555555555555';
const _base = '/api/v1/care-returns-api/returns';

Map<String, Object?> _options({
  String order = _order,
  int lines = 1,
  String expires = '2026-12-28T10:30:00Z',
}) => {
  'data': {
    'contract_version': 'care-return-options.v1',
    'order_id': order,
    'captured_at': '2026-12-28T10:00:00Z',
    'eligibility_expires_at': expires,
    'resolution': 'RETURN_AND_REFUND',
    'max_requested_lines': 50,
    'max_evidence_files': 6,
    'lines': [
      for (var i = 1; i <= lines; i++)
        {
          'order_line_id': 'L$i',
          'sku': 'MX-500',
          'product_name': i == 1 ? 'Mè xửng giòn' : '',
          'purchased_quantity': 3,
          'order_reported_available_quantity': 2,
        },
    ],
  },
};

Map<String, Object?> _history({
  List<Object?>? items,
  String order = _order,
  String? next,
}) => {
  'data': {
    'contract_version': 'care-customer-intakes.v1',
    'order_id': order,
    'observed_at': '2026-12-28T10:00:00Z',
    'order_admission_state': 'NOT_QUERIED',
    'items':
        items ??
        [
          {
            'intake_id': _case,
            'created_at': '2026-12-27T02:00:00Z',
            'local_state': 'CASE_COMMITTED',
            'case_id': _case,
          },
          {
            'intake_id': _pending,
            'created_at': '2026-12-27T03:00:00Z',
            'local_state': 'PENDING_LOCAL',
          },
        ],
    'has_more': next != null,
    'next_after_intake_id': ?next,
  },
};

Matcher _fails(FailureKind kind) =>
    throwsA(isA<ApiException>().having((e) => e.failure.kind, 'kind', kind));

void main() {
  RestReturnsRepository repository(FakeApi api, {String? owner = 'C1'}) =>
      RestReturnsRepository(
        api.client,
        customerId: () => owner,
        store: MemoryReturnIntakeStore(),
        scope: 'test',
      );

  group('preparation lookup', () {
    test('reads what the Order service reports, and nothing else', () async {
      final api = FakeApi((_) => FakeReply(_options(lines: 2)));
      final value = await repository(api).options(' ${_order.toUpperCase()} ');
      expect(api.requests.single.method, 'GET');
      expect(api.requests.single.path, '$_base/orders/$_order/intake-options');
      expect(value.orderId, _order);
      expect(value.maxLines, 50);
      expect(value.maxFiles, 6);
      expect(value.validFor, const Duration(minutes: 3));
      final line = value.lines.first;
      expect(
        (line.name, line.sku, line.purchased, line.available),
        ('Mè xửng giòn', 'MX-500', 3, 2),
      );
      expect(value.lines.last.name, 'MX-500');
    });

    test('an eligibility that ends sooner shortens the snapshot', () async {
      final api = FakeApi(
        (_) => FakeReply(_options(expires: '2026-12-28T10:01:00Z')),
      );
      final value = await repository(api).options(_order);
      expect(value.validFor, const Duration(minutes: 1));
    });

    test('a reply for another order is refused', () async {
      final api = FakeApi((_) => FakeReply(_options(order: _case)));
      await expectLater(
        repository(api).options(_order),
        throwsA(isA<FormatException>()),
      );
    });

    test('a value that is not an order id never reaches a URL', () async {
      final api = FakeApi((_) => FakeReply(_options()));
      for (final id in ['OM-1', '../returns', '']) {
        await expectLater(
          repository(api).options(id),
          _fails(FailureKind.validation),
        );
        await expectLater(
          repository(api).intakes(id),
          _fails(FailureKind.validation),
        );
      }
      expect(api.requests, isEmpty);
    });

    test('signing in is required', () async {
      final api = FakeApi((_) => FakeReply(_options()));
      await expectLater(
        repository(api, owner: null).options(_order),
        _fails(FailureKind.unauthenticated),
      );
      expect(api.requests, isEmpty);
    });
  });

  group('intake history lookup', () {
    test('maps states and links only a committed case', () async {
      final api = FakeApi((_) => FakeReply(_history()));
      final value = await repository(api).intakes(_order);
      expect(api.requests.single.method, 'GET');
      expect(api.requests.single.path, '$_base/orders/$_order/intakes');
      expect(api.requests.single.queryParameters, isEmpty);
      expect(value.items.map((i) => (i.state, i.caseId)), [
        (ReturnIntakeState.committed, _case),
        (ReturnIntakeState.pending, null),
      ]);
      expect(value.nextAfter, isNull);
      expect(value.validFor, const Duration(minutes: 3));
    });

    test('the next page starts after the given intake', () async {
      final api = FakeApi((_) => FakeReply(_history(next: _pending)));
      final value = await repository(api).intakes(_order, after: _case);
      expect(api.requests.single.queryParameters, {'after_intake_id': _case});
      expect(value.nextAfter, _pending);
    });

    test('inconsistent records are refused', () async {
      for (final body in [
        _history(order: _case),
        _history(
          items: [
            {
              'intake_id': _case,
              'created_at': '2026-12-27T02:00:00Z',
              'local_state': 'CASE_COMMITTED',
              'case_id': _pending,
            },
          ],
        ),
        _history(
          items: [
            {
              'intake_id': _case,
              'created_at': '2026-12-27T02:00:00Z',
              'local_state': 'SOMETHING_NEW',
            },
          ],
        ),
      ]) {
        final api = FakeApi((_) => FakeReply(body));
        await expectLater(
          repository(api).intakes(_order),
          throwsA(isA<FormatException>()),
        );
      }
    });
  });

  group('exchange', () {
    test('is sent as the same-product resolution', () async {
      final api = FakeApi(
        (_) => const FakeReply({
          'data': {
            'contract_version': 'care-return-intake-receipt.v1',
            'case_id': _case,
            'order_id': _order,
            'created_at': '2026-12-28T10:00:00Z',
          },
        }, 201),
      );
      await repository(api).create(
        const ReturnDraft(
          orderId: _order,
          quantities: {'L1': 1},
          reason: 'WRONG_ITEM',
          details: 'Giao nhầm quy cách.',
          resolution: ReturnResolution.exchange,
        ),
        idempotencyKey: 'key-0000-0000-0001',
      );
      expect(
        (api.requests.single.data as Map)['requested_resolution'],
        'EXCHANGE_SAME_SKU',
      );
    });

    test('changing only the resolution makes a different request', () async {
      final keys = <Object?>[];
      final api = FakeApi((request) {
        if (request.method == 'POST') {
          keys.add(request.headers['Idempotency-Key']);
        }
        return const FakeReply({}, 500);
      });
      final cubit = ReturnsCubit(_FixedContext(repository(api)));
      await cubit.load(_order);
      ReturnDraft draft(ReturnResolution resolution) => ReturnDraft(
        orderId: _order,
        quantities: const {'L1': 1},
        reason: 'WRONG_ITEM',
        details: 'Giao nhầm quy cách.',
        resolution: resolution,
      );
      await cubit.submit(draft(ReturnResolution.refund));
      cubit.reset();
      await cubit.load(_order);
      await cubit.submit(draft(ReturnResolution.exchange));
      // The first command is still unresolved, so the second is never sent.
      expect(keys, hasLength(1));
      expect(cubit.state.context!.unresolved, isNotNull);
      await cubit.close();
    });
  });

  test('a typed order id in capitals still opens the request form', () async {
    final api = FakeApi(
      (request) => FakeReply(
        request.path.endsWith('/intakes')
            ? _history(items: const [])
            : _options(),
      ),
    );
    final value = await repository(api).context(_order.toUpperCase());
    expect(value.orderId, _order);
    expect(value.lines, hasLength(1));
  });

  test('more than 50 lines are refused before anything is sent', () async {
    final api = FakeApi((_) => const FakeReply({}, 500));
    final cubit = ReturnsCubit(_FixedContext(repository(api), lines: 51));
    await cubit.load(_order);
    await cubit.submit(
      ReturnDraft(
        orderId: _order,
        quantities: {for (var i = 1; i <= 51; i++) 'L$i': 1},
        reason: 'WRONG_ITEM',
        details: 'Giao nhầm quy cách.',
      ),
    );
    expect(cubit.state.error, contains('50'));
    expect(api.requests, isEmpty);
    await cubit.close();
  });

  group('lookup state', () {
    ReturnLookupCubit<String> cubit(
      Future<String> Function(String order, String? after) read, {
      Duration valid = const Duration(minutes: 3),
    }) => ReturnLookupCubit<String>(
      read,
      validFor: (_) => valid,
      fallback: 'Chưa tra cứu được.',
    );

    test('shows the value, and reloads the same page on request', () async {
      final calls = <(String, String?)>[];
      final c = cubit((order, after) async {
        calls.add((order, after));
        return 'v${calls.length}';
      });
      await c.lookup('O1', after: 'I1');
      expect(c.state.value, 'v1');
      await c.reload();
      expect(c.state.value, 'v2');
      expect(calls, [('O1', 'I1'), ('O1', 'I1')]);
      await c.close();
    });

    test('an empty order id asks for one without a request', () async {
      final c = cubit((_, _) async => fail('no request expected'));
      await c.lookup('  ');
      expect(c.state.error, 'Nhập mã đơn hàng.');
      await c.close();
    });

    test('a reply for an edited order id is dropped', () async {
      final reply = Completer<String>();
      final c = cubit((_, _) => reply.future);
      final pending = c.lookup('O1');
      expect(c.state.loading, isTrue);
      c.edited();
      reply.complete('old');
      await pending;
      expect(c.state.value, isNull);
      expect(c.state.loading, isFalse);
      expect(c.state.canReload, isFalse);
      await c.close();
    });

    test('a failure is shown once and never retried by itself', () async {
      var calls = 0;
      final c = cubit((_, _) async {
        calls++;
        throw const FormatException('bad');
      });
      await c.lookup('O1');
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(c.state.error, 'Chưa tra cứu được.');
      expect(c.state.canReload, isTrue);
      expect(calls, 1);
      await c.close();
    });

    test('an old value is removed instead of refreshed', () async {
      var calls = 0;
      final c = cubit((_, _) async {
        calls++;
        return 'v';
      }, valid: const Duration(milliseconds: 10));
      await c.lookup('O1');
      expect(c.state.value, 'v');
      await Future<void>.delayed(const Duration(milliseconds: 40));
      expect(c.state.value, isNull);
      expect(c.state.error, contains('đã cũ'));
      expect(calls, 1);
      await c.close();
    });
  });
}

/// Answers [context] locally so a test counts only what a submit sends.
class _FixedContext implements ReturnsRepository {
  _FixedContext(this._inner, {this.lines = 1});
  final RestReturnsRepository _inner;
  final int lines;

  @override
  Future<ReturnFormContext> context(String orderId) async {
    final stored = await _inner.store.read('C1', 'test', orderId);
    return ReturnFormContext(
      orderId: orderId,
      collectsEvidenceAndBank: false,
      unresolved: stored == null
          ? null
          : UnresolvedReturn(canRetry: stored.canRetry),
      lines: [
        for (var i = 1; i <= lines; i++)
          ReturnLine(id: 'L$i', name: 'Mè xửng', variant: 'MX', maximum: 1),
      ],
    );
  }

  @override
  Future<String> create(ReturnDraft draft, {required String idempotencyKey}) =>
      _inner.create(draft, idempotencyKey: idempotencyKey);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}
