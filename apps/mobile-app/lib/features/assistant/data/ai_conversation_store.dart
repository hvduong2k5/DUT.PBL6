import 'dart:convert';

import 'package:equatable/equatable.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

class AiConversation extends Equatable {
  const AiConversation({required this.id, this.guestToken, this.customerId});
  final String id;

  /// Proves ownership of a guest conversation; kept in secure storage only.
  final String? guestToken;

  /// Who was signed in on this device. A customer whose session the service
  /// refused also has a [guestToken].
  final String? customerId;
  bool get isGuest => guestToken != null;
  @override
  List<Object?> get props => [id, guestToken, customerId];
}

abstract interface class AiConversationStore {
  Future<AiConversation?> read();
  Future<void> write(AiConversation conversation);
  Future<void> clear();
}

class MemoryAiConversationStore implements AiConversationStore {
  AiConversation? _value;
  @override
  Future<AiConversation?> read() async => _value;
  @override
  Future<void> write(AiConversation conversation) async =>
      _value = conversation;
  @override
  Future<void> clear() async => _value = null;
}

class SecureAiConversationStore implements AiConversationStore {
  const SecureAiConversationStore(
    this.scope, {
    this.storage = const FlutterSecureStorage(),
  });
  final String scope;
  final FlutterSecureStorage storage;
  String get key => 'oma_ai_chat_v1_${base64Url.encode(utf8.encode(scope))}';

  @override
  Future<AiConversation?> read() async {
    try {
      final value = await storage.read(key: key);
      if (value == null) return null;
      final json = jsonDecode(value) as Map;
      return AiConversation(
        id: json['id'] as String,
        guestToken: json['guest_token'] as String?,
        customerId: json['customer_id'] as String?,
      );
    } catch (_) {
      // Only a resume pointer is lost; a new conversation replaces it.
      return null;
    }
  }

  @override
  Future<void> write(AiConversation conversation) => storage.write(
    key: key,
    value: jsonEncode({
      'id': conversation.id,
      'guest_token': conversation.guestToken,
      'customer_id': conversation.customerId,
    }),
  );
  @override
  Future<void> clear() => storage.delete(key: key);
}
