import 'dart:convert';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/returns/data/rest_returns_repository.dart';
import 'package:mobile_app/features/returns/data/return_intake_store.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/returns_cubit.dart';

import '../../support/fake_api.dart';

const orderId = '22222222-2222-4222-8222-222222222222';
const caseId = '44444444-4444-4444-8444-444444444444';
const base = '/api/v1/care-returns-api/returns';

Map<String, Object?> options({Duration valid = const Duration(minutes: 30)}) {
  final now = DateTime.now().toUtc();
  return {
    'data': {
      'contract_version': 'care-return-options.v1',
      'order_id': orderId,
      'captured_at': now.toIso8601String(),
      'eligibility_expires_at': now.add(valid).toIso8601String(),
      'resolution': 'RETURN_AND_REFUND',
      'max_requested_lines': 50,
      'max_evidence_files': 6,
      'lines': [
        {
          'order_line_id': 'L1',
          'sku': 'MX-500',
          'product_name': 'Mè xửng giòn',
          'purchased_quantity': 3,
          'order_reported_available_quantity': 2,
        },
        {
          'order_line_id': 'L2',
          'sku': 'TS-150',
          'product_name': 'Trà sen',
          'purchased_quantity': 1,
          'order_reported_available_quantity': 1,
        },
      ],
    },
  };
}

Map<String, Object?> history([List<Object?> items = const []]) => {
  'data': {'order_id': orderId, 'items': items, 'has_more': false},
};

const receipt = {
  'data': {
    'contract_version': 'care-return-intake-receipt.v1',
    'case_id': caseId,
    'order_id': orderId,
    'created_at': '2026-12-23T03:00:00Z',
  },
};

Map<String, Object?> caseJson({
  String status = 'NEEDS_INFORMATION',
  String refund = 'APPROVED',
}) => {
  'case_id': caseId,
  'case_number': 'RT-2026-0009',
  'order_id': orderId,
  'status': status,
  'revision': 4,
  'lines': [
    {
      'case_line_id': 'C1',
      'product_name': 'Mè xửng giòn',
      'requested_quantity': 2,
    },
  ],
  'refund': {'status': refund, 'amount_minor': 690000, 'currency': 'VND'},
  'customer_note': 'Hộp bị ẩm.',
  'evidence_file_ids': null,
  'supplements': [
    {
      'messageId': 'S1',
      'message': 'Đã gửi thêm mô tả.',
      'fileIds': [],
      'occurredAt': '2026-12-23T02:00:00Z',
    },
  ],
  'created_at': '2026-12-22T02:00:00Z',
  'updated_at': '2026-12-23T02:00:00Z',
};

const draft = ReturnDraft(
  orderId: orderId,
  quantities: {'L1': 2, 'L2': 1},
  reason: 'QUALITY_ISSUE',
  details: 'Hộp bánh bị ẩm khi mở ra.',
);

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  late MemoryReturnIntakeStore store;
  setUp(() => store = MemoryReturnIntakeStore());
  RestReturnsRepository repository(FakeApi api, {String? owner = 'C1'}) =>
      RestReturnsRepository(
        api.client,
        customerId: () => owner,
        store: store,
        scope: 'test',
      );
  FakeReply ready(RequestOptions options) {
    if (options.path.endsWith('/intakes') && options.method == 'GET') {
      return FakeReply(history());
    }
    if (options.path.endsWith('/intake-options')) return FakeReply(optionsNow);
    return const FakeReply(receipt, 201);
  }

  test('form lines come from Care intake options, without bank data', () async {
    final api = FakeApi(ready);
    final context = await repository(api).context(orderId);
    expect(api.requests.map((r) => r.path), [
      '$base/orders/$orderId/intakes',
      '$base/orders/$orderId/intake-options',
    ]);
    expect(context.blockingMessage, isNull);
    expect(context.collectsEvidenceAndBank, isFalse);
    expect(context.lines.map((l) => (l.id, l.name, l.maximum)), [
      ('L1', 'Mè xửng giòn', 2),
      ('L2', 'Trà sen', 1),
    ]);
    expect(context.lines.first.price, isNull);
    expect(context.expiresAt!.isAfter(DateTime.now()), isTrue);
  });

  test(
    'an order that already has an intake cannot open a second one',
    () async {
      final api = FakeApi(
        (_) => FakeReply(
          history([
            {
              'intake_id': caseId,
              'created_at': '2026-12-22T02:00:00Z',
              'local_state': 'CASE_COMMITTED',
              'case_id': caseId,
            },
          ]),
        ),
      );
      final context = await repository(api).context(orderId);
      expect(context.blockingMessage, contains('đã có yêu cầu'));
      expect(context.lines, isEmpty);
      expect(api.requests, hasLength(1));
    },
  );

  test(
    'intake sends the exact command and forgets it once committed',
    () async {
      final api = FakeApi(ready);
      final id = await repository(
        api,
      ).create(draft, idempotencyKey: 'key-0000-0000-0001');
      expect(id, caseId);
      expect(api.requests.single.path, '$base/intakes');
      expect(
        api.requests.single.headers['Idempotency-Key'],
        'key-0000-0000-0001',
      );
      expect(api.requests.single.data, {
        'order_id': orderId,
        'requested_resolution': 'RETURN_AND_REFUND',
        'reason_code': 'QUALITY_ISSUE',
        'customer_note': 'Hộp bánh bị ẩm khi mở ra.',
        'lines': [
          {'order_line_id': 'L1', 'quantity': 2},
          {'order_line_id': 'L2', 'quantity': 1},
        ],
        'evidence_file_ids': <String>[],
      });
      expect(await store.read('C1', 'test', orderId), isNull);
    },
  );

  test(
    'a lost reply survives a restart and resumes with the same key',
    () async {
      final failing = FakeApi((_) => const FakeReply({}, 503));
      await expectLater(
        repository(failing).create(draft, idempotencyKey: 'key-0000-0000-0001'),
        throwsA(
          isA<ReturnUnresolvedException>().having(
            (e) => e.canRetry,
            'canRetry',
            isTrue,
          ),
        ),
      );

      // A new repository instance stands for the next app start.
      final api = FakeApi(ready);
      final reopened = await repository(api).context(orderId);
      expect(reopened.unresolved!.canRetry, isTrue);
      expect(api.requests, isEmpty);
      expect(await repository(api).resume(orderId), caseId);
      expect(
        api.requests.single.headers['Idempotency-Key'],
        failing.requests.single.headers['Idempotency-Key'],
      );
      expect(
        jsonEncode(api.requests.single.data),
        jsonEncode(failing.requests.single.data),
      );
      expect(await store.read('C1', 'test', orderId), isNull);
    },
  );

  test('an unresolved request blocks a different one for the order', () async {
    final failing = FakeApi((_) => const FakeReply({}, 503));
    final source = repository(failing);
    await expectLater(
      source.create(draft, idempotencyKey: 'key-0000-0000-0001'),
      throwsA(isA<ReturnUnresolvedException>()),
    );
    await expectLater(
      source.create(
        const ReturnDraft(
          orderId: orderId,
          quantities: {'L1': 1},
          reason: 'OTHER',
          details: 'Nội dung khác hẳn.',
        ),
        idempotencyKey: 'key-0000-0000-0002',
      ),
      throwsA(isA<ReturnUnresolvedException>()),
    );
    expect(failing.requests, hasLength(1));
  });

  test('a rejected intake is kept for support and is not resent', () async {
    final api = FakeApi((_) => const FakeReply({}, 409));
    final source = repository(api);
    await expectLater(
      source.create(draft, idempotencyKey: 'key-0000-0000-0001'),
      throwsA(
        isA<ReturnUnresolvedException>().having(
          (e) => e.canRetry,
          'canRetry',
          isFalse,
        ),
      ),
    );
    expect((await source.context(orderId)).unresolved!.canRetry, isFalse);
    await expectLater(source.resume(orderId), throwsA(isA<ApiException>()));
    expect(api.requests, hasLength(1));
  });

  test('a receipt for another order is not accepted', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'data': {...receipt['data']!, 'order_id': caseId},
      }, 201),
    );
    await expectLater(
      repository(api).create(draft, idempotencyKey: 'key-0000-0000-0001'),
      throwsA(isA<ReturnUnresolvedException>()),
    );
    expect(await store.read('C1', 'test', orderId), isNotNull);
  });

  test('nothing is sent when the command cannot be stored first', () async {
    final api = FakeApi(ready);
    await expectLater(
      RestReturnsRepository(
        api.client,
        customerId: () => 'C1',
        store: _BrokenStore(),
        scope: 'test',
      ).create(draft, idempotencyKey: 'key-0000-0000-0001'),
      throwsA(isA<ApiException>()),
    );
    expect(api.requests, isEmpty);
  });

  test('a note over 2000 UTF-8 bytes is refused before it is stored', () async {
    final api = FakeApi(ready);
    await expectLater(
      repository(api).create(
        ReturnDraft(
          orderId: orderId,
          quantities: const {'L1': 1},
          reason: 'OTHER',
          details: 'ệ' * 900,
        ),
        idempotencyKey: 'key-0000-0000-0001',
      ),
      throwsA(
        isA<ApiException>().having(
          (e) => e.failure.kind,
          'kind',
          FailureKind.validation,
        ),
      ),
    );
    expect(api.requests, isEmpty);
    expect(await store.read('C1', 'test', orderId), isNull);
  });

  test('stored command stays with its customer', () async {
    final failing = FakeApi((_) => const FakeReply({}, 503));
    await expectLater(
      repository(failing).create(draft, idempotencyKey: 'key-0000-0000-0001'),
      throwsA(isA<ReturnUnresolvedException>()),
    );
    final other = await repository(
      FakeApi(ready),
      owner: 'C2',
    ).context(orderId);
    expect(other.unresolved, isNull);
  });

  test('secure store round-trips a command and clears it', () async {
    const secure = SecureReturnIntakeStore();
    const command = ReturnIntakeCommand(
      owner: 'C1',
      scope: 'test',
      orderId: orderId,
      key: 'key-0000-0000-0001',
      body: {'order_id': orderId},
    );
    await secure.write(command);
    final loaded = await secure.read('C1', 'test', orderId);
    expect(loaded!.key, command.key);
    expect(loaded.body, command.body);
    expect(loaded.canRetry, isTrue);
    await secure.clear('C1', 'test', orderId);
    expect(await secure.read('C1', 'test', orderId), isNull);
  });

  test('case detail maps status, refund progress and history', () async {
    final api = FakeApi((_) => FakeReply(caseJson()));
    final value = await repository(api).detail(caseId);
    expect(api.requests.single.path, '$base/$caseId');
    expect(value.number, 'RT-2026-0009');
    expect(value.statusLabel, 'Cần bổ sung thông tin');
    expect(value.needsInformation, isTrue);
    expect(value.lines.single.name, 'Mè xửng giòn');
    expect(value.lines.single.quantity, 2);
    expect(value.refund!.amount, Money.vnd(690000));
    expect(value.refund!.confirmed, isFalse);
    expect(value.refund!.label, 'Đã duyệt, chờ chuyển yêu cầu sang kế toán');
    expect(value.supplements.single.message, 'Đã gửi thêm mô tả.');
  });

  test('only SUCCEEDED confirms the refund', () async {
    for (final status in [
      'NOT_REQUIRED',
      'PENDING_APPROVAL',
      'APPROVED',
      'REQUESTED',
      'PROCESSING',
      'FAILED',
      'SOMETHING_NEW',
    ]) {
      expect(ReturnRefund(status, Money.vnd(1)).confirmed, isFalse);
    }
    expect(ReturnRefund('SUCCEEDED', Money.vnd(1)).confirmed, isTrue);
  });

  test('case list reports whether another page exists', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'items': [caseJson()],
        'total': 21,
        'page': 1,
        'pageSize': 20,
      }),
    );
    final page = await repository(api).cases();
    expect(api.requests.single.path, base);
    expect(api.requests.single.queryParameters, {'page': 1, 'pageSize': 20});
    expect(page.items.single.number, 'RT-2026-0009');
    expect(page.hasMore, isTrue);
  });

  test('supplement carries the revision the customer was reading', () async {
    final api = FakeApi((_) => FakeReply(caseJson()));
    final source = repository(api);
    final value = await source.detail(caseId);
    await source.supplement(
      value,
      'Ảnh chụp cho thấy hộp ẩm.',
      idempotencyKey: 'key-0000-0000-0003',
    );
    expect(api.requests.last.path, '$base/$caseId/supplements');
    expect(api.requests.last.data, {
      'expected_revision': 4,
      'message': 'Ảnh chụp cho thấy hộp ẩm.',
      'fileIds': <String>[],
    });
    expect(api.requests.last.headers['Idempotency-Key'], 'key-0000-0000-0003');
  });

  test(
    'cubit submits a Care request without evidence or bank account',
    () async {
      final api = FakeApi(ready);
      final cubit = ReturnsCubit(repository(api));
      await cubit.load(orderId);
      await cubit.submit(draft);
      expect(cubit.state.createdId, caseId);
      await cubit.close();
    },
  );

  test('cubit offers a retry of the same request after a lost reply', () async {
    var down = true;
    final api = FakeApi((options) {
      if (options.method == 'POST' && down) return const FakeReply({}, 503);
      return ready(options);
    });
    final cubit = ReturnsCubit(repository(api));
    await cubit.load(orderId);
    await cubit.submit(draft);
    expect(cubit.state.context!.unresolved!.canRetry, isTrue);
    expect(cubit.state.createdId, isNull);
    down = false;
    await cubit.resume();
    expect(cubit.state.createdId, caseId);
    await cubit.close();
  });

  test('cubit refreshes expired options instead of submitting them', () async {
    var valid = const Duration(milliseconds: -1);
    final api = FakeApi((request) {
      if (request.path.endsWith('/intake-options')) {
        return FakeReply(options(valid: valid));
      }
      return ready(request);
    });
    final cubit = ReturnsCubit(repository(api));
    await cubit.load(orderId);
    valid = const Duration(minutes: 30);
    await cubit.submit(draft);
    expect(api.requests.where((r) => r.method == 'POST'), isEmpty);
    expect(cubit.state.error, contains('cập nhật'));
    expect(cubit.state.context!.expiresAt!.isAfter(DateTime.now()), isTrue);
    await cubit.close();
  });

  testWidgets('after-sales lists cases and opens one', (tester) async {
    final dependencies = RepositoryFactory.create(
      mode: DataSourceMode.mock,
      localMvpCheckout: false,
    );
    await tester.runAsync(
      () => dependencies.authRepository.login(
        phoneNumber: '0905123456',
        password: 'legacy',
      ),
    );
    await tester.pumpWidget(
      OmaApp(initialLocation: '/after-sales', dependencies: dependencies),
    );
    await tester.pumpAndSettle();
    expect(find.text('Hồ sơ hậu mãi'), findsOneWidget);
    expect(find.textContaining('Cần bổ sung thông tin'), findsOneWidget);
    expect(find.textContaining('Đã hoàn tiền'), findsOneWidget);
    await tester.tap(find.textContaining('Cần bổ sung thông tin'));
    await tester.pumpAndSettle();
    expect(find.text('Hồ sơ đổi trả'), findsOneWidget);
    final field = find.byWidgetPredicate(
      (w) => w is TextField && w.decoration?.labelText == 'Nội dung bổ sung',
    );
    await tester.scrollUntilVisible(
      field,
      250,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.enterText(field, 'Hộp bị ẩm ở góc trái.');
    await tester.ensureVisible(find.text('Gửi bổ sung'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Gửi bổ sung'));
    await tester.pumpAndSettle();
    expect(find.text('Gửi bổ sung'), findsNothing);
    await tester.drag(find.byType(Scrollable).first, const Offset(0, 2000));
    await tester.pumpAndSettle();
    expect(find.text('Đang xem xét'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('Cập nhật trạng thái'),
      250,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.text('Cập nhật trạng thái'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });
}

Map<String, Object?> get optionsNow => options();

class _BrokenStore implements ReturnIntakeStore {
  @override
  Future<ReturnIntakeCommand?> read(String o, String s, String id) async =>
      null;
  @override
  Future<void> write(ReturnIntakeCommand command) async =>
      throw StateError('storage');
  @override
  Future<void> clear(String o, String s, String id) async {}
}
