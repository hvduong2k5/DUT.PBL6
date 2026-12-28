import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/data/guest_session.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import 'package:mobile_app/features/orders/data/rest_mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/domain/guest_order_book.dart';
import 'package:mobile_app/features/orders/domain/mvp_order_models.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';
import 'package:uuid/uuid.dart';

/// Orders placed without an account. The guest session reads the order; its
/// payment needs a short grant for that single order.
class GuestMvpOrdersRepository implements MvpOrdersRepository {
  GuestMvpOrdersRepository(this._client, this._sessions, this._book);
  final ApiClient _client;
  final GuestSessions _sessions;
  final GuestOrderBook _book;

  /// Order id to grant. A new grant ends the previous one, so reads share it.
  final _grants = <String, Future<String>>{};

  @override
  Future<MvpOrder> order(String id) async {
    await _sessions.token();
    if (!_book.orders.any((order) => order.id == id && _book.canOpen(order))) {
      throw guestSessionExpired;
    }
    final order = await _sessions.run(
      () => RestMvpOrdersRepository(
        _client,
        // Order lists cancelling for its owner but refuses it to guests.
        withheldActions: const {'CANCEL'},
      ).order(id),
    );
    await _book.describe(order);
    return order;
  }

  Future<String> _grant(String id) => _grants[id] ??= _sessions
      .run(() async {
        final grant = await _client.postJson(
          '/api/v1/orders/${checkoutId(id)}/guest-payment-access',
          headers: {'Idempotency-Key': const Uuid().v4()},
        );
        if (grant['order_id'] != id) {
          throw const FormatException('Payment grant identity mismatch');
        }
        return checkoutText(grant['access_token']);
      })
      .onError<Object>((error, stack) {
        _grants.remove(id);
        Error.throwWithStackTrace(error, stack);
      });

  Future<T> _granted<T>(
    String id,
    Future<T> Function(RestMvpOrdersRepository orders) read,
  ) async {
    Future<T> attempt(Future<String> grant) async =>
        read(RestMvpOrdersRepository(_client, paymentBearer: await grant));
    final grant = _grant(id);
    try {
      return await attempt(grant);
    } on ApiException catch (error) {
      if (identical(error, guestSessionExpired) ||
          error.failure.kind != FailureKind.unauthenticated) {
        rethrow;
      }
      // The grant lasts minutes. Replace it once, unless another read did.
      if (identical(_grants[id], grant)) _grants.remove(id);
      return attempt(_grant(id));
    }
  }

  @override
  Future<MvpPaymentStatus> payment(String id) =>
      _granted(id, (orders) => orders.payment(id));
  @override
  Future<MvpPaymentInstructions> instructions(String id) =>
      _granted(id, (orders) => orders.instructions(id));

  @override
  Future<MvpOrderPageData> firstPage() => throw _accountOnly;
  @override
  Future<MvpCancellation> cancel(MvpCancellationCommand command) =>
      throw _accountOnly;
  static const _accountOnly = ApiException(
    Failure(
      kind: FailureKind.forbidden,
      message: 'Đơn đặt không đăng nhập chưa hỗ trợ thao tác này trên app.',
    ),
  );
}
