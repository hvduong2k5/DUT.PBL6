import 'dart:convert';
import 'package:cryptography/cryptography.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/data/guest_session.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/cart/domain/cart_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';

/// The cart of a visitor. Without a session it is empty, not an error.
class GuestCartRepository implements CartRepository {
  const GuestCartRepository(this._cart, this._sessions);
  final CartRepository _cart;
  final GuestSessions _sessions;

  Future<Cart> _orEmpty(Future<Cart> Function() request) async {
    try {
      return await _sessions.run(request);
    } on ApiException catch (error) {
      if (!identical(error, guestSessionExpired)) rethrow;
      return const Cart();
    }
  }

  @override
  Future<Cart> getCart() => _orEmpty(_cart.getCart);

  @override
  Future<Cart> add(
    Product product,
    ProductVariant variant,
    int quantity,
  ) async {
    Future<Cart> send() async {
      await _sessions.ensure();
      return _sessions.run(() => _cart.add(product, variant, quantity));
    }

    try {
      return await send();
    } on ApiException catch (error) {
      if (!identical(error, guestSessionExpired)) rethrow;
      // Refused before anything was added: a new session may take the line.
      return send();
    }
  }

  @override
  Future<Cart> update(String itemId, int quantity) =>
      _orEmpty(() => _cart.update(itemId, quantity));
  @override
  Future<Cart> remove(String itemId) => _orEmpty(() => _cart.remove(itemId));
  @override
  Future<Cart> clear() => _orEmpty(_cart.clear);
}

/// Moves a visitor's cart into the account that has just signed in.
class GuestCartMerge {
  GuestCartMerge({
    required this._customer,
    required this._guest,
    required this._sessions,
  });
  final ApiClient _customer, _guest;
  final GuestSessions _sessions;
  Future<CartMergeNotice?>? _running;

  /// Null when there is nothing to tell. Never fails: the account cart must
  /// open whatever happens to the guest cart.
  Future<CartMergeNotice?> run() =>
      _running ??= _run().whenComplete(() => _running = null);

  Future<CartMergeNotice?> _run() async {
    final token = await _sessions.token();
    if (token == null) return null;
    try {
      final cart = await _sessions.run(() => _guest.getJson('/api/v1/cart'));
      // Merging ends the session, and with it the visitor's access to orders
      // already placed. An empty cart is not worth that.
      if ((cart['items'] as List).isEmpty) return null;
      final result = await _customer.postJson(
        '/api/v1/cart',
        data: {'guest_token': token},
        headers: {'Idempotency-Key': await _key(token)},
      );
      await _sessions.forget(token);
      return _notice(result);
    } on ApiException catch (error) {
      final code = error.failure.code;
      if (identical(error, guestSessionExpired)) return null;
      if (error.failure.kind == FailureKind.unauthenticated &&
          code == 'GUEST_SESSION_INVALID') {
        await _sessions.forget(token);
        return null;
      }
      return _failed;
    } catch (_) {
      return _failed;
    }
  }

  static const _failed = CartMergeNotice(
    'Chưa gộp được giỏ hàng bạn chọn trước khi đăng nhập. Giỏ đó vẫn được giữ lại.',
    retry: true,
  );

  /// The same key for every attempt, so a repeated merge adds nothing twice.
  static Future<String> _key(String token) async {
    final hash = await Sha256().hash(utf8.encode('cart-merge:$token'));
    return [
      for (final byte in hash.bytes) byte.toRadixString(16).padLeft(2, '0'),
    ].join();
  }

  static CartMergeNotice? _notice(Map<String, dynamic> result) {
    int count(String status) => (result['items'] as List? ?? const [])
        .where((item) => item is Map && item['status'] == status)
        .length;
    final dropped = count('dropped'), adjusted = count('adjusted');
    if (dropped + adjusted == 0) return null;
    return CartMergeNotice(
      [
        'Đã gộp giỏ hàng bạn chọn trước khi đăng nhập.',
        if (dropped > 0)
          '$dropped sản phẩm không thêm được vì đã ngừng bán hoặc giỏ đã đầy.',
        if (adjusted > 0)
          '$adjusted sản phẩm được giảm số lượng theo giới hạn.',
      ].join(' '),
    );
  }
}
