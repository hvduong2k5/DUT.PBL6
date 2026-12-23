import 'dart:convert';

import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/network/guest_fallback.dart';
import 'package:mobile_app/features/assistant/data/ai_conversation_store.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:uuid/uuid.dart';

const _shopping = '/api/v1/ai/shopping';
const _consent = '/api/v1/ai/consent';

class RestAiChatRepository implements AiChatRepository {
  RestAiChatRepository(
    this._client, {
    required this.customerId,
    required this.store,
    GuestFallback? access,
  }) : _access = access ?? GuestFallback(customerId);
  final ApiClient _client;
  final String? Function() customerId;
  final AiConversationStore store;
  final GuestFallback _access;
  AiConversation? _current;
  String? _createKey;
  int _generation = 0;

  Map<String, String> _owner(AiConversation conversation) => {
    'X-Guest-Conversation-Token': ?conversation.guestToken,
  };

  String _path(AiConversation conversation) =>
      '$_shopping/conversations/${Uri.encodeComponent(conversation.id)}';

  AiConversation get _open =>
      _current ?? (throw StateError('No open conversation'));

  @override
  Future<List<AiHistoryMessage>> open() async {
    final generation = ++_generation;
    _current = null;
    final saved = await store.read();
    if (saved != null && saved.customerId == customerId()) {
      try {
        final json = await _client.getJson(
          _path(saved),
          headers: _owner(saved),
          anonymous: saved.isGuest,
        );
        _use(saved, generation);
        return [
          for (final message in json['messages'] as List? ?? const [])
            if (message case {
              'role': final String role,
              'content': final String content,
            } when role == 'user' || role == 'assistant')
              AiHistoryMessage(AiChatRole.values.byName(role), content),
        ];
      } on ApiException catch (error) {
        final gone = switch (error.failure.kind) {
          FailureKind.notFound || FailureKind.forbidden => true,
          // A guest is refused only because its token no longer matches.
          FailureKind.unauthenticated => saved.isGuest,
          _ => false,
        };
        // An outage must not cost the customer their conversation.
        if (!gone) rethrow;
      }
    }
    await _create(generation);
    return const [];
  }

  @override
  Future<void> startOver() async {
    final generation = ++_generation;
    _current = null;
    await store.clear();
    await _create(generation);
  }

  Future<void> _create(int generation) async {
    final customer = customerId();
    // The service replays this key, so a lost reply creates nothing twice.
    final key = _createKey ??= const Uuid().v4();
    final json = await _access.run(
      (anonymous) => _client.postJson(
        '$_shopping/conversations',
        data: const <String, Object?>{},
        headers: {'Idempotency-Key': key},
        repeatable: true,
        anonymous: anonymous,
      ),
    );
    _createKey = null;
    final conversation = switch (json) {
      {'conversation_id': final String id, 'owner_type': 'customer'}
          when id.isNotEmpty && customer != null =>
        AiConversation(id: id, customerId: customer),
      {
        'conversation_id': final String id,
        'owner_type': 'guest',
        'guest_token': final String token,
      }
          when id.isNotEmpty && token.isNotEmpty =>
        AiConversation(id: id, guestToken: token, customerId: customer),
      _ => throw const FormatException('Unexpected conversation'),
    };
    _use(conversation, generation);
    try {
      await store.write(conversation);
    } catch (_) {
      // The chat still works; it just cannot be resumed after a restart.
    }
  }

  void _use(AiConversation conversation, int generation) {
    if (generation != _generation) throw StateError('Conversation replaced');
    _current = conversation;
  }

  @override
  Stream<AiChatEvent> send(String text) async* {
    final conversation = _open;
    final bytes = await _client.postStream(
      '${_path(conversation)}/messages',
      data: {'content': text},
      headers: {'Accept': 'text/event-stream', ..._owner(conversation)},
      // The answer is composed before the first byte; the gateway allows 65 s.
      receiveTimeout: const Duration(seconds: 70),
      anonymous: conversation.isGuest,
    );
    final lines = bytes.transform(utf8.decoder).transform(const LineSplitter());
    await for (final line in lines) {
      if (!line.startsWith('data:')) continue;
      final event = _event(line.substring(5));
      if (event != null) yield event;
    }
  }

  static AiChatEvent? _event(String data) {
    final Object? json;
    try {
      json = jsonDecode(data);
    } on FormatException {
      return null;
    }
    return switch (json) {
      {'type': 'token', 'text': final String text} => AiChatToken(text),
      {'type': 'product_cards', 'cards': final List cards} => AiChatCards([
        for (final card in cards) ?_card(card),
      ]),
      {'type': 'citations', 'items': final List items} => AiChatCitations(
        items.whereType<String>().toList(),
      ),
      {'type': 'done'} => AiChatDone(
        suggestCatalog: json['fallback_url'] != null,
        needsLogin: json['needs_login'] == true,
      ),
      {'type': 'error', 'message': final String message} => AiChatFailed(
        message,
        suggestCatalog: json['fallback_url'] != null,
      ),
      _ => null,
    };
  }

  static AiProductCard? _card(Object? json) {
    if (json case {
      'id': final String id,
      'name': final String name,
    } when id.isNotEmpty && name.isNotEmpty) {
      final price = json['price_vnd'], stock = json['stock'];
      final image = json['thumbnail_url'];
      return AiProductCard(
        id: id,
        name: name,
        sku: json['sku'] as String? ?? '',
        description: json['description'] as String? ?? '',
        price: price is int && price >= 0 ? Money.vnd(price) : null,
        stock: stock is int && stock >= 0 ? stock : null,
        imageUrl: image is String && image.startsWith('https://') ? image : '',
      );
    }
    return null;
  }

  @override
  Future<void> feedback(String productId, AiFeedback signal) async {
    final conversation = _open;
    await _client.postJson(
      '$_shopping/feedback',
      data: {
        'conversation_id': conversation.id,
        'product_id': productId,
        'signal': signal.code,
      },
      headers: {'Idempotency-Key': const Uuid().v4(), ..._owner(conversation)},
      repeatable: true,
      anonymous: conversation.isGuest,
    );
  }

  @override
  Future<bool> historyUse() async =>
      (await _client.getJson(_consent))['history_use'] as bool;

  @override
  Future<bool> setHistoryUse(bool value) async =>
      (await _client.putJson(
            _consent,
            data: {'history_use': value},
          ))['history_use']
          as bool;
}
