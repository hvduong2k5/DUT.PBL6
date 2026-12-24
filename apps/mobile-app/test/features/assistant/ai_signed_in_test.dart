import 'dart:convert';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/guest_fallback.dart';
import 'package:mobile_app/features/assistant/data/ai_conversation_store.dart';
import 'package:mobile_app/features/assistant/data/rest_ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_cubit.dart';
import 'package:mobile_app/features/catalog/data/mock_catalog_repository.dart';
import 'package:mobile_app/features/recommendations/data/recommendations_repositories.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';
import '../account/live_account_activation_test.dart'
    show LiveServer, liveDependencies;
import '../cart/mvp_cart_transport_test.dart' show ScriptedAdapter;

ResponseBody _json(int status, Object body) => ResponseBody.fromString(
  jsonEncode(body),
  status,
  headers: {
    Headers.contentTypeHeader: [Headers.jsonContentType],
  },
);

/// The deployed AI service: visitors carry no credential, customers a token
/// that the service may refuse.
class _AiService {
  _AiService(this.accepts);
  final bool Function(String token) accepts;
  String token = 'Bearer old';
  int refreshes = 0;
  int? outage;
  late final adapter = ScriptedAdapter((request) {
    if (outage case final status?) {
      return _json(status, {'code': 'auth_not_configured', 'message': 'down'});
    }
    final credential = request.headers['Authorization'] as String?;
    if (credential != null && !accepts(credential)) {
      return _json(401, {'code': 'invalid_token', 'message': 'invalid'});
    }
    if (request.path.endsWith('/recommendations')) {
      return _json(200, {'items': <Object>[]});
    }
    if (request.path.endsWith('/messages')) {
      return ResponseBody.fromString('data: {"type":"done"}\n\n', 200);
    }
    if (request.method == 'GET') return _json(200, {'messages': <Object>[]});
    return _json(201, {
      'conversation_id': 'conversation-1',
      'owner_type': credential == null ? 'guest' : 'customer',
      'guest_token': credential == null ? 'guest-secret' : null,
    });
  });
  late final client =
      ApiClient(
          dio: Dio(BaseOptions(baseUrl: 'https://ai.test'))
            ..httpClientAdapter = adapter,
          manageCookies: false,
          accessTokenReader: () async => token.substring('Bearer '.length),
        )
        ..recoverSession = () async {
          refreshes++;
          token = 'Bearer fresh';
          return true;
        };
  List<Object?> get credentials => [
    for (final request in adapter.requests) request.headers['Authorization'],
  ];
}

class _AsksToSignIn implements AiChatRepository {
  @override
  Future<List<AiHistoryMessage>> open() async => const [];
  @override
  Stream<AiChatEvent> send(String text) => Stream.fromIterable(const [
    AiChatToken('Bạn đăng nhập để xem đơn nhé.'),
    AiChatDone(needsLogin: true),
  ]);
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  late MemoryAiConversationStore store;
  setUp(() => store = MemoryAiConversationStore());
  RestAiChatRepository chatOf(_AiService service) => RestAiChatRepository(
    service.client,
    customerId: () => 'customer-1',
    store: store,
  );

  test('an expired session is refreshed without an error', () async {
    final service = _AiService((token) => token == 'Bearer fresh');
    final chat = chatOf(service);
    expect(await chat.open(), isEmpty);
    expect(service.credentials, ['Bearer old', 'Bearer fresh']);
    expect((await store.read())!.guestToken, isNull);

    service.token = 'Bearer old';
    expect(await chat.send('Xin chào').toList(), [const AiChatDone()]);
    expect(service.refreshes, 2);
  });

  test('a refused customer still chats, as a visitor', () async {
    final service = _AiService((_) => false);
    final chat = chatOf(service);
    expect(await chat.open(), isEmpty);
    expect(await chat.send('Xin chào').toList(), [const AiChatDone()]);
    expect(service.credentials, ['Bearer old', 'Bearer fresh', null, null]);
    expect(
      service.adapter.requests.last.headers['X-Guest-Conversation-Token'],
      'guest-secret',
    );

    // The next visit resumes that conversation, again without the account.
    await chatOf(service).open();
    expect(service.adapter.requests.last.method, 'GET');
    expect(service.credentials.last, isNull);
    expect(service.refreshes, 1);
  });

  test(
    'suggestions fall back too, and the refusal is asked only once',
    () async {
      final service = _AiService((_) => false);
      final rail = RestRecommendationsRepository(
        service.client,
        MockCatalogRepository(),
        access: GuestFallback(() => 'customer-1'),
      );
      await rail.list(RecommendationPlacement.home);
      await rail.list(RecommendationPlacement.home);
      expect(service.credentials, ['Bearer old', 'Bearer fresh', null, null]);
      expect(service.refreshes, 1);
    },
  );

  test(
    'an outage is reported with its code, not hidden as a visitor',
    () async {
      final service = _AiService((_) => true)..outage = 500;
      final cubit = AiChatCubit(chatOf(service));
      await cubit.open();
      expect(service.adapter.requests, hasLength(1));
      expect(cubit.state.error, contains('auth_not_configured'));
      await cubit.close();
    },
  );

  testWidgets('a signed-in customer is led to orders, not to sign in again', (
    tester,
  ) async {
    FlutterSecureStorage.setMockInitialValues({});
    await tester.pumpWidget(
      OmaApp(
        initialLocation: '/assistant',
        dependencies: liveDependencies(
          LiveServer(status: 'ACTIVE', phone: '+84905123456'),
          chat: _AsksToSignIn(),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'Đơn của tôi đâu?');
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Gửi tin nhắn'));
    await tester.pumpAndSettle();
    expect(find.text('Xem đơn hàng của bạn'), findsOneWidget);
    expect(find.text('Đăng nhập'), findsNothing);
  });
}
