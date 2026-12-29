import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/domain/auth_models.dart';
import 'package:mobile_app/features/auth/data/identity_purchase_guards.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import 'package:mobile_app/features/orders/domain/guest_order_book.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/domain/mvp_order_models.dart';

/// The repository that serves [user]: a visitor buys through [guest], an
/// account through [customer]. Accounts that may not buy are refused.
T _serving<T extends Object>(AuthUser? user, T customer, [T? guest]) {
  if (user == null) {
    return guest ??
        (throw const ApiException(
          Failure(
            kind: FailureKind.unauthenticated,
            message: 'Vui lòng đăng nhập để mua hàng.',
          ),
        ));
  }
  requireCustomerPurchase(user);
  return customer;
}

class IdentityMvpPurchaseGuard implements MvpPurchaseRepository {
  IdentityMvpPurchaseGuard(this.inner, this.user, {this.guest});
  final MvpPurchaseRepository inner;
  final MvpPurchaseRepository? guest;
  MvpPurchaseRepository get _current => _serving(user(), inner, guest);
  final AuthUser? Function() user;
  @override
  Future<MvpCart> cart() => _current.cart();

  @override
  Future<List<MvpSavedAddress>> savedAddresses() => _current.savedAddresses();

  @override
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) => _current.quote(
    cartRevision: cartRevision,
    addressId: addressId,
    voucherCode: voucherCode,
    paymentMethod: paymentMethod,
  );
}

class IdentityMvpCheckoutGuard implements MvpCheckoutRepository {
  IdentityMvpCheckoutGuard(this.inner, this.user, {this.guest});
  final MvpCheckoutRepository inner;
  final MvpCheckoutRepository? guest;
  MvpCheckoutRepository get _current => _serving(user(), inner, guest);
  final AuthUser? Function() user;
  @override
  Future<MvpCheckoutOperation> accept(
    MvpCheckoutInput input, {
    required String key,
  }) => _current.accept(input, key: key);

  @override
  Future<MvpCheckoutOperation> operation(String id) => _current.operation(id);
}

class IdentityMvpOrdersGuard implements MvpOrdersRepository {
  IdentityMvpOrdersGuard(this.inner, this.user, {this.guest, this.guestOrders});
  final MvpOrdersRepository inner;
  final MvpOrdersRepository? guest;

  /// Orders placed without an account keep their own access after sign-in.
  final GuestOrderBook? guestOrders;
  final AuthUser? Function() user;

  Future<MvpOrdersRepository> _of(String id) async {
    await guestOrders?.load();
    if (guest != null && guestOrders!.contains(id)) return guest!;
    return _serving(user(), inner);
  }

  @override
  Future<MvpOrderPageData> firstPage() async =>
      _serving(user(), inner).firstPage();
  @override
  Future<MvpOrder> order(String id) async => (await _of(id)).order(id);
  @override
  Future<MvpPaymentStatus> payment(String id) async =>
      (await _of(id)).payment(id);
  @override
  Future<MvpPaymentInstructions> instructions(String id) async =>
      (await _of(id)).instructions(id);
  @override
  Future<MvpCancellation> cancel(MvpCancellationCommand command) async =>
      (await _of(command.orderId)).cancel(command);
}
