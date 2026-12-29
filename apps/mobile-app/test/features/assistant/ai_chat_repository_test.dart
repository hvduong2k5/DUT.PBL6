import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/assistant/data/ai_conversation_store.dart';
import 'package:mobile_app/features/assistant/data/rest_ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';

import '../../support/fake_api.dart';

const _conversations = '/api/v1/ai/shopping/conversations';
const _guest = {
  'conversation_id': 'conv-guest-1',
  'owner_type': 'guest',
  'expires_at': '2027-01-01T00:00:00Z',
  'guest_token': 'guest-token',
};
const _customer = {
  'conversation_id': 'conv-customer-1',
  'owner_type': 'customer',
  'expires_at': '2027-01-01T00:00:00Z',
  'guest_token': null,
};
const _detail = {
  'conversation_id': 'conv-guest-1',
  'owner_type': 'guest',
  'slots': <String, Object?>{},
  'messages': [
    {'role': 'system', 'content': 'hidden'},
    {'role': 'user', 'content': 'Chào'},
    {'role': 'assistant', 'content': 'Chào bạn'},
  ],
};

FakeReply _stream(List<List<int>> chunks) => FakeReply(
  ResponseBody(
    Stream.fromIterable([for (final c in chunks) Uint8List.fromList(c)]),
    200,
  ),
);

void main() {
  late MemoryAiConversationStore store;
  String? customer;
  setUp(() {
    store = MemoryAiConversationStore();
    customer = null;
  });
  RestAiChatRepository repository(FakeApi api) => RestAiChatRepository(
    api.client,
    customerId: () => customer,
    store: store,
  );

  test('a guest gets a conversation and proves it with the token', () async {
    final api = FakeApi(
      (r) => r.path.endsWith('/messages')
          ? _stream([])
          : const FakeReply(_guest, 201),
    );
    final chat = repository(api);
    expect(await chat.open(), isEmpty);
    await chat.send('Tìm quà').toList();
    final [create, message] = api.requests;
    expect(create.method, 'POST');
    expect(create.path, _conversations);
    expect(
      create.headers['Idempotency-Key'],
      matches(RegExp(r'^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$')),
    );
    expect(message.path, '$_conversations/conv-guest-1/messages');
    expect(message.data, {'content': 'Tìm quà'});
    expect(message.headers['X-Guest-Conversation-Token'], 'guest-token');
    expect(message.headers['Accept'], 'text/event-stream');
  });

  test('the next visit resumes the same conversation', () async {
    await repository(FakeApi((_) => const FakeReply(_guest, 201))).open();
    final api = FakeApi((_) => const FakeReply(_detail));
    final history = await repository(api).open();
    expect(history, const [
      AiHistoryMessage(AiChatRole.user, 'Chào'),
      AiHistoryMessage(AiChatRole.assistant, 'Chào bạn'),
    ]);
    expect(api.requests.single.method, 'GET');
    expect(api.requests.single.path, '$_conversations/conv-guest-1');
    expect(
      api.requests.single.headers['X-Guest-Conversation-Token'],
      'guest-token',
    );
  });

  test('another owner never sees the stored conversation', () async {
    await repository(FakeApi((_) => const FakeReply(_guest, 201))).open();
    customer = 'customer-a';
    final first = FakeApi((_) => const FakeReply(_customer, 201));
    await repository(first).open();
    expect(first.requests.single.method, 'POST');
    customer = 'customer-b';
    final second = FakeApi((_) => const FakeReply(_customer, 201));
    await repository(second).open();
    expect(second.requests.single.method, 'POST');
  });

  test('an expired conversation is replaced, an outage is not', () async {
    await repository(FakeApi((_) => const FakeReply(_guest, 201))).open();
    final down = FakeApi((_) => const FakeReply({}, 503));
    await expectLater(repository(down).open(), throwsA(isA<ApiException>()));
    expect(down.requests, hasLength(1));
    final expired = FakeApi(
      (r) => r.method == 'GET'
          ? const FakeReply({}, 404)
          : const FakeReply(_guest, 201),
    );
    expect(await repository(expired).open(), isEmpty);
    expect(expired.requests.map((r) => r.method), ['GET', 'POST']);
  });

  test('a lost create reply is retried with the same key', () async {
    var attempts = 0;
    final api = FakeApi(
      (_) => ++attempts == 1
          ? const FakeReply({}, 503)
          : const FakeReply(_guest, 201),
    );
    final chat = repository(api);
    await expectLater(chat.open(), throwsA(isA<ApiException>()));
    await chat.open();
    await chat.startOver();
    final keys = [
      for (final r in api.requests)
        if (r.method == 'POST') r.headers['Idempotency-Key'],
    ];
    expect(keys[0], keys[1]);
    expect(keys[2], isNot(keys[1]));
  });

  test('events survive split bytes and unknown payloads', () async {
    final body = utf8.encode(
      'data: {"type":"token","text":"Mè xửng"}\r\n\r\n'
      'data: not json\n\n'
      'data: {"type":"future"}\n\n'
      'data: ${jsonEncode({
        'type': 'product_cards',
        'cards': [
          {'id': 'p1', 'sku': 'MX-500', 'name': 'Mè xửng', 'price_vnd': 85000, 'description': 'Giòn', 'stock': 3, 'url': '/products/me-xung', 'thumbnail_url': 'https://img.test/a.webp'},
          {'id': '', 'name': 'Thiếu id'},
        ],
      })}\n\n'
      'data: {"type":"citations","items":["Chính sách giao hàng"]}\n\n'
      'data: {"type":"done","intent":"shopping","fallback_url":"/products","needs_login":true}\n\n',
    );
    final api = FakeApi(
      (r) => r.path.endsWith('/messages')
          ? _stream([
              for (var i = 0; i < body.length; i += 7)
                body.sublist(i, i + 7 > body.length ? body.length : i + 7),
            ])
          : const FakeReply(_guest, 201),
    );
    final chat = repository(api);
    await chat.open();
    expect(await chat.send('x').toList(), [
      const AiChatToken('Mè xửng'),
      AiChatCards([
        AiProductCard(
          id: 'p1',
          sku: 'MX-500',
          name: 'Mè xửng',
          description: 'Giòn',
          price: Money.vnd(85000),
          stock: 3,
          imageUrl: 'https://img.test/a.webp',
        ),
      ]),
      const AiChatCitations(['Chính sách giao hàng']),
      const AiChatDone(suggestCatalog: true, needsLogin: true),
    ]);
  });

  test('a service error event keeps its message', () async {
    final api = FakeApi(
      (r) => r.path.endsWith('/messages')
          ? _stream([
              utf8.encode(
                'data: {"type":"error","code":"llm_unavailable","message":"Đang bận"}\n\n',
              ),
            ])
          : const FakeReply(_guest, 201),
    );
    final chat = repository(api);
    await chat.open();
    expect(await chat.send('x').toList(), [const AiChatFailed('Đang bận')]);
  });

  test('feedback and history consent follow the contract', () async {
    customer = 'customer-a';
    final api = FakeApi(
      (r) => r.path.endsWith('/consent')
          ? FakeReply(r.method == 'PUT' ? r.data : {'history_use': false})
          : r.path.endsWith('/feedback')
          ? const FakeReply({'status': 'recorded'})
          : const FakeReply(_customer, 201),
    );
    final chat = repository(api);
    await chat.open();
    await chat.feedback('p1', AiFeedback.notHelpful);
    expect(await chat.historyUse(), isFalse);
    expect(await chat.setHistoryUse(true), isTrue);
    final feedback = api.requests[1];
    expect(feedback.path, '/api/v1/ai/shopping/feedback');
    expect(feedback.data, {
      'conversation_id': 'conv-customer-1',
      'product_id': 'p1',
      'signal': 'not_helpful',
    });
    expect(feedback.headers['Idempotency-Key'], isNotEmpty);
    expect(feedback.headers.containsKey('X-Guest-Conversation-Token'), isFalse);
    expect(api.requests.last.method, 'PUT');
    expect(api.requests.last.path, '/api/v1/ai/consent');
    expect(api.requests.last.data, {'history_use': true});
  });

  test('the secure store round-trips and ignores damaged data', () async {
    FlutterSecureStorage.setMockInitialValues({});
    const secure = SecureAiConversationStore('https://api.test');
    expect(await secure.read(), isNull);
    const conversation = AiConversation(id: 'conv-guest-1', guestToken: 't');
    await secure.write(conversation);
    expect(await secure.read(), conversation);
    expect(
      await const SecureAiConversationStore('https://other.test').read(),
      isNull,
    );
    await secure.storage.write(key: secure.key, value: 'broken');
    expect(await secure.read(), isNull);
    await secure.clear();
    expect(await secure.storage.read(key: secure.key), isNull);
  });
}
