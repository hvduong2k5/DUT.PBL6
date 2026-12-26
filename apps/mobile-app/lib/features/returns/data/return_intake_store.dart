import 'dart:convert';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// The original request and its retry key, kept until the server confirms it.
class ReturnIntakeCommand {
  const ReturnIntakeCommand({
    required this.owner,
    required this.scope,
    required this.orderId,
    required this.key,
    required this.body,
    this.canRetry = true,
  });
  factory ReturnIntakeCommand.fromJson(Map<String, dynamic> json) =>
      ReturnIntakeCommand(
        owner: json['owner'] as String,
        scope: json['scope'] as String,
        orderId: json['order_id'] as String,
        key: json['key'] as String,
        body: Map<String, dynamic>.from(json['body'] as Map),
        canRetry: json['can_retry'] as bool,
      );
  final String owner, scope, orderId, key;
  final Map<String, dynamic> body;
  final bool canRetry;
  ReturnIntakeCommand rejected() => ReturnIntakeCommand(
    owner: owner,
    scope: scope,
    orderId: orderId,
    key: key,
    body: body,
    canRetry: false,
  );
  Map<String, dynamic> toJson() => {
    'owner': owner,
    'scope': scope,
    'order_id': orderId,
    'key': key,
    'body': body,
    'can_retry': canRetry,
  };
}

abstract interface class ReturnIntakeStore {
  Future<ReturnIntakeCommand?> read(String owner, String scope, String orderId);
  Future<void> write(ReturnIntakeCommand command);
  Future<void> clear(String owner, String scope, String orderId);
}

String _key(String owner, String scope, String id) =>
    'oma_return_v1_${base64Url.encode(utf8.encode(jsonEncode([scope, owner, id])))}';

class MemoryReturnIntakeStore implements ReturnIntakeStore {
  final _records = <String, ReturnIntakeCommand>{};
  @override
  Future<ReturnIntakeCommand?> read(
    String owner,
    String scope,
    String orderId,
  ) async => _records[_key(owner, scope, orderId)];
  @override
  Future<void> write(ReturnIntakeCommand command) async =>
      _records[_key(command.owner, command.scope, command.orderId)] = command;
  @override
  Future<void> clear(String owner, String scope, String orderId) async =>
      _records.remove(_key(owner, scope, orderId));
}

class SecureReturnIntakeStore implements ReturnIntakeStore {
  const SecureReturnIntakeStore({this.storage = const FlutterSecureStorage()});
  final FlutterSecureStorage storage;
  @override
  Future<ReturnIntakeCommand?> read(
    String owner,
    String scope,
    String orderId,
  ) async {
    final value = await storage.read(key: _key(owner, scope, orderId));
    if (value == null) return null;
    final command = ReturnIntakeCommand.fromJson(
      Map<String, dynamic>.from(jsonDecode(value) as Map),
    );
    if (command.owner != owner ||
        command.scope != scope ||
        command.orderId != orderId) {
      throw const FormatException('Return intake ownership mismatch');
    }
    return command;
  }

  @override
  Future<void> write(ReturnIntakeCommand command) => storage.write(
    key: _key(command.owner, command.scope, command.orderId),
    value: jsonEncode(command.toJson()),
  );
  @override
  Future<void> clear(String owner, String scope, String orderId) =>
      storage.delete(key: _key(owner, scope, orderId));
}
