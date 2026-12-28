import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';

const guestSessionExpired = ApiException(
  Failure(
    kind: FailureKind.unauthenticated,
    code: 'GUEST_SESSION_EXPIRED',
    message:
        'Phiên mua hàng không đăng nhập đã kết thúc trên máy này. Nếu đã đặt đơn, hãy liên hệ cửa hàng kèm mã đơn.',
  ),
);

/// The anonymous Order session that a visitor's cart and orders belong to.
/// The service alone decides when it ends, so a wrong device clock is harmless.
class GuestSessions extends ChangeNotifier {
  GuestSessions(
    this._client, {
    required String scope,
    this._storage = const FlutterSecureStorage(),
  }) : _key = 'oma_guest_session_v1_${base64Url.encode(utf8.encode(scope))}';
  final ApiClient _client;
  final FlutterSecureStorage _storage;
  final String _key;
  ({String id, String token})? _session;
  Future<void>? _loading;
  Future<String>? _issuing;

  /// Known once [token] has completed.
  String? get id => _session?.id;

  Future<String?> token() async {
    await (_loading ??= _load());
    return _session?.token;
  }

  Future<void> _load() async {
    try {
      final raw = await _storage.read(key: _key);
      if (raw == null) return;
      _session = _parse(jsonDecode(raw));
      notifyListeners();
    } catch (_) {
      // An unreadable session cannot be used; the next purchase opens another.
    }
  }

  static ({String id, String token}) _parse(Object? json) {
    if (json case {
      'session_id': final String id,
      'access_token': final String token,
    } when id.isNotEmpty && token.isNotEmpty) {
      return (id: id, token: token);
    }
    throw const FormatException('Invalid guest session');
  }

  /// Opens a session unless there is one. Only a purchase calls this: the
  /// service allows few sessions per address.
  Future<String> ensure() async =>
      await token() ??
      await (_issuing ??= _issue().whenComplete(() => _issuing = null));

  Future<String> _issue() async {
    final session = _parse(
      await _client.postJson(
        '/api/v1/guest-sessions',
        data: const <String, Object>{},
        anonymous: true,
      ),
    );
    await _set(session);
    return session.token;
  }

  /// Forgets the session that [token] belongs to, never a newer one.
  Future<void> forget(String token) async {
    if (_session?.token == token) await _set(null);
  }

  Future<void> _set(({String id, String token})? session) async {
    _session = session;
    notifyListeners();
    try {
      await _storage.write(
        key: _key,
        value: session == null
            ? null
            : jsonEncode({
                'session_id': session.id,
                'access_token': session.token,
              }),
      );
    } catch (_) {
      // The session still works until the app closes.
    }
  }

  /// Runs a request that needs the current session. A refusal ends it here too.
  Future<T> run<T>(Future<T> Function() request) async {
    final token = await this.token();
    if (token == null) throw guestSessionExpired;
    try {
      return await request();
    } on ApiException catch (error) {
      if (error.failure.kind != FailureKind.unauthenticated) rethrow;
      await forget(token);
      throw guestSessionExpired;
    }
  }
}
