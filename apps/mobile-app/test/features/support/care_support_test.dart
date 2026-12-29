import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/domain/auth_models.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/support/data/rest_support_repository.dart';
import 'package:mobile_app/features/support/domain/support_repository.dart';
import 'package:mobile_app/features/support/presentation/support_cubit.dart';
import 'package:mobile_app/features/support/presentation/support_pages.dart';

import '../../support/fake_api.dart';

const ticketId = '11111111-1111-4111-8111-111111111111';
const orderId = '22222222-2222-4222-8222-222222222222';
const key = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';

Map<String, Object?> ticketJson({String status = 'WAITING_CUSTOMER'}) => {
  'id': ticketId,
  'code': 'TK-2026-0007',
  'subject': 'Hộp quà bị móp',
  'category': 'PRODUCT_QUALITY',
  'priority': 'HIGH',
  'status': status,
  'order_id': orderId,
  'version': 3,
  'first_response_due_at': '2026-12-23T04:00:00Z',
  'resolution_due_at': '2026-12-25T04:00:00Z',
  'created_at': '2026-12-22T04:00:00Z',
  'updated_at': '2026-12-23T02:00:00Z',
  'messages': [
    {
      'id': 'm1',
      'sender_type': 'CUSTOMER',
      'direction': 'INBOUND',
      'delivery_status': 'DELIVERED',
      'content': 'Hộp quà của tôi bị móp góc.',
      'file_ids': [],
      'created_at': '2026-12-22T04:00:00Z',
    },
    {
      'id': 'm2',
      'sender_type': 'STAFF',
      'direction': 'OUTBOUND',
      'delivery_status': 'DELIVERED',
      'content': 'Bạn gửi thêm ảnh giúp Ban Tri Kỷ nhé.',
      'file_ids': ['33333333-3333-4333-8333-333333333333'],
      'created_at': '2026-12-22T05:00:00Z',
    },
  ],
};

class _Repository extends Mock implements SupportRepository {}

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  RestSupportRepository repository(FakeApi api) => RestSupportRepository(
    api.client,
    currentUser: () => const AuthUser(
      id: 'customer',
      phoneNumber: '0905000000',
      fullName: 'Khách Huế',
    ),
    linkableOrders: () async => const [
      SupportLinkedOrder(orderId, 'OM-1', 'Đã giao hàng', ''),
    ],
  );

  test(
    'context offers Care categories, no priority choice, own orders',
    () async {
      final api = FakeApi((_) => const FakeReply({}));
      final context = await repository(api).context();
      expect(api.requests, isEmpty);
      expect(context.guest, isFalse);
      expect(context.customerName, 'Khách Huế');
      expect(context.subjects.map((s) => s.code), [
        'ORDER',
        'PAYMENT',
        'SHIPPING',
        'PRODUCT_QUALITY',
        'RETURN_REFUND',
        'ACCOUNT',
        'OTHER',
      ]);
      expect(context.priorities, isEmpty);
      expect(context.orders.single.number, 'OM-1');
    },
  );

  test('context still opens when the order list cannot be loaded', () async {
    final api = FakeApi((_) => const FakeReply({}));
    final context = await RestSupportRepository(
      api.client,
      currentUser: () => null,
      linkableOrders: () async => throw StateError('offline'),
    ).context();
    expect(context.orders, isEmpty);
    expect(context.subjects, isNotEmpty);
  });

  test('create sends only the Care command fields', () async {
    final api = FakeApi((_) => FakeReply({'data': ticketJson()}, 201));
    final id = await repository(api).create(
      subject: 'PRODUCT_QUALITY',
      title: 'Hộp quà bị móp',
      message: 'Hộp quà của tôi bị móp góc.',
      priority: '',
      orderId: orderId,
      idempotencyKey: key,
    );
    expect(id, ticketId);
    expect(api.requests.single.path, '/api/v1/care-api/tickets');
    expect(api.requests.single.data, {
      'subject': 'Hộp quà bị móp',
      'category': 'PRODUCT_QUALITY',
      'message': 'Hộp quà của tôi bị móp góc.',
      'order_id': orderId,
    });
    expect(api.requests.single.headers['Idempotency-Key'], key);
  });

  test('create omits order_id when no order is linked', () async {
    final api = FakeApi((_) => FakeReply({'data': ticketJson()}, 201));
    await repository(api).create(
      subject: 'OTHER',
      title: 'Hỏi bảo quản',
      message: 'Xin hướng dẫn bảo quản.',
      priority: '',
      orderId: '',
      idempotencyKey: key,
    );
    expect((api.requests.single.data as Map).containsKey('order_id'), isFalse);
  });

  test('detail maps Vietnamese status, category, senders and files', () async {
    final api = FakeApi((_) => FakeReply({'data': ticketJson()}));
    final ticket = await repository(api).ticket(ticketId);
    expect(api.requests.single.path, '/api/v1/care-api/tickets/$ticketId');
    expect(ticket.number, 'TK-2026-0007');
    expect(ticket.status, 'Chờ bạn phản hồi');
    expect(ticket.subject, 'Chất lượng sản phẩm');
    expect(ticket.priority, 'Ưu tiên cao');
    expect(ticket.order!.id, orderId);
    expect(ticket.messages.map((m) => m.sender), ['Bạn', 'Ban Tri Kỷ']);
    expect(ticket.messages.last.attachments, hasLength(1));
    expect(ticket.canReply, isTrue);
  });

  test('only a closed ticket stops replies', () async {
    Future<bool> canReply(String status) async => (await repository(
      FakeApi((_) => FakeReply({'data': ticketJson(status: status)})),
    ).ticket(ticketId)).canReply;
    expect(await canReply('RESOLVED'), isTrue);
    expect(await canReply('CLOSED'), isFalse);
  });

  test('an id that is not a Care uuid never reaches the network', () async {
    final api = FakeApi((_) => const FakeReply({}));
    await expectLater(
      repository(api).ticket('../orders'),
      throwsA(
        isA<ApiException>().having(
          (e) => e.failure.kind,
          'kind',
          FailureKind.notFound,
        ),
      ),
    );
    expect(api.requests, isEmpty);
  });

  test('list pages with limit and the opaque cursor', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'data': [ticketJson()..remove('messages')],
        'meta': {'next_cursor': 'next+/='},
      }),
    );
    final page = await repository(api).tickets(cursor: 'cur+/=');
    expect(api.requests.single.path, '/api/v1/care-api/tickets');
    expect(api.requests.single.queryParameters, {
      'limit': 20,
      'cursor': 'cur+/=',
    });
    expect(page.items.single.number, 'TK-2026-0007');
    expect(page.items.single.status, 'Chờ bạn phản hồi');
    expect(page.nextCursor, 'next+/=');
  });

  test('reply posts content only and returns the stored message', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'data': {
          'id': 'm3',
          'sender_type': 'CUSTOMER',
          'content': 'Tôi gửi thêm thông tin.',
          'file_ids': [],
          'created_at': '2026-12-23T02:00:00Z',
        },
      }, 201),
    );
    final message = await repository(
      api,
    ).reply(ticketId, 'Tôi gửi thêm thông tin.', idempotencyKey: key);
    expect(
      api.requests.single.path,
      '/api/v1/care-api/tickets/$ticketId/messages',
    );
    expect(api.requests.single.data, {'content': 'Tôi gửi thêm thông tin.'});
    expect(message.id, 'm3');
    expect(message.role, 'CUSTOMER');
  });

  test(
    'the English proxy error becomes Vietnamese and keeps its code',
    () async {
      final api = FakeApi(
        (_) => const FakeReply({
          'code': 'CARE_UNAVAILABLE',
          'message': 'Unable to process Care request.',
          'requestId': 'r1',
          'errors': [],
        }, 503),
      );
      await expectLater(
        repository(api).ticket(ticketId),
        throwsA(
          isA<ApiException>()
              .having((e) => e.failure.message, 'message', contains('hỗ trợ'))
              .having((e) => e.failure.code, 'code', 'CARE_UNAVAILABLE')
              .having((e) => e.failure.requestId, 'requestId', 'r1'),
        ),
      );
    },
  );

  test('cubit submits without a priority when Care offers none', () async {
    final api = FakeApi((_) => FakeReply({'data': ticketJson()}, 201));
    final cubit = SupportCubit(repository(api));
    await cubit.loadContext();
    await cubit.create(
      subject: 'OTHER',
      title: 'Hỏi bảo quản',
      message: 'Xin hướng dẫn bảo quản.',
      priority: '',
      orderId: '',
    );
    expect(cubit.state.createdId, ticketId);
    await cubit.close();
  });

  test('list cubit keeps loaded tickets when the next page fails', () async {
    final source = _Repository();
    final first = SupportTicketSummary(
      id: ticketId,
      number: 'TK-1',
      title: 'Một',
      subject: 'Khác',
      status: 'Đã tiếp nhận',
      updatedAt: DateTime.utc(2026, 12, 23),
    );
    when(() => source.tickets(cursor: null)).thenAnswer(
      (_) async => SupportTicketPageData(items: [first], nextCursor: 'c1'),
    );
    when(() => source.tickets(cursor: 'c1')).thenThrow(StateError('offline'));
    final cubit = SupportTicketsCubit(source);
    await cubit.load();
    await cubit.loadMore();
    expect(cubit.state.items, [first]);
    expect(cubit.state.error, isNotNull);
    expect(cubit.state.nextCursor, 'c1');
    await cubit.close();
  });

  testWidgets('request form hides the priority section when Care has none', (
    tester,
  ) async {
    final api = FakeApi((_) => const FakeReply({}));
    await tester.pumpWidget(
      MaterialApp(
        home: BlocProvider(
          create: (_) => SupportCubit(repository(api))..loadContext(),
          child: const SupportRequestPage(),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Gửi yêu cầu đến Ban Tri Kỷ'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.textContaining('Ưu tiên mong muốn'), findsNothing);
    expect(find.text('3 · Nội dung yêu cầu'), findsOneWidget);
  });

  testWidgets('account opens the ticket list and a ticket from it', (
    tester,
  ) async {
    await tester.pumpWidget(const OmaApp(initialLocation: '/support/tickets'));
    await tester.pumpAndSettle();
    expect(find.text('Yêu cầu hỗ trợ của tôi'), findsOneWidget);
    expect(find.text('Chưa có yêu cầu hỗ trợ'), findsOneWidget);
    await tester.tap(find.text('Gửi yêu cầu mới'));
    await tester.pumpAndSettle();
    expect(find.text('Trao đổi cùng Ban Tri Kỷ'), findsOneWidget);
  });

  test('login can return to the ticket list', () {
    expect(safeAuthReturnLocation('/support/tickets'), '/support/tickets');
  });
}
