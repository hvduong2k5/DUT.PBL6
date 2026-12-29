import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/account/domain/address_repository.dart';
import 'package:mobile_app/features/auth/data/guest_session.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/data/rest_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/orders/domain/guest_order_book.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';

/// Quotes a visitor's cart for the address they typed on this device.
class GuestMvpPurchaseRepository implements MvpPurchaseRepository {
  const GuestMvpPurchaseRepository(
    this._purchase,
    this._addresses,
    this._sessions,
  );
  final RestMvpPurchaseRepository _purchase;
  final AddressRepository _addresses;
  final GuestSessions _sessions;

  @override
  Future<MvpCart> cart() async => await _sessions.token() == null
      ? MvpCart.fromJson(const {'revision': 0, 'items': <Object>[]})
      : await _sessions.run(_purchase.cart);

  @override
  Future<List<MvpSavedAddress>> savedAddresses() async => [
    for (final address in await _addresses.addresses())
      MvpSavedAddress.fromJson({
        'id': address.id,
        'recipient_name': address.recipientName,
        'phone_number': address.phoneNumber,
        'street_address': address.streetAddress,
        'province_code': address.provinceCode,
        'ward_code': address.wardCode,
        'province_name': address.province,
        'ward_name': address.ward,
      }),
  ];

  @override
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) async {
    final address = (await savedAddresses())
        .where((address) => address.id == addressId)
        .firstOrNull;
    if (address == null) {
      throw const ApiException(
        Failure(
          kind: FailureKind.validation,
          message: 'Vui lòng nhập lại địa chỉ nhận hàng.',
        ),
      );
    }
    return _sessions.run(
      () => _purchase.quoteFor(
        cartRevision: cartRevision,
        voucherCode: voucherCode,
        paymentMethod: paymentMethod,
        destination: {
          'address': {
            'recipient_name': address.recipient,
            'phone': address.phone,
            'street': address.street,
            'ward_code': address.wardCode,
            'province_code': address.provinceCode,
          },
        },
      ),
    );
  }
}

/// Places a visitor's order and remembers it on this device.
class GuestMvpCheckoutRepository implements MvpCheckoutRepository {
  const GuestMvpCheckoutRepository(
    this._checkout,
    this._sessions,
    this._book,
    this._orders,
  );
  final MvpCheckoutRepository _checkout;
  final GuestSessions _sessions;
  final GuestOrderBook _book;
  final MvpOrdersRepository _orders;

  Future<MvpCheckoutOperation> _run(
    Future<MvpCheckoutOperation> Function() request,
  ) async {
    final operation = await _sessions.run(request);
    final id = operation.orderId;
    if (id != null && await _book.record(id)) {
      // Reading the order notes its code, which the visitor needs once the
      // session has ended. The order stands without it.
      _orders.order(id).ignore();
    }
    return operation;
  }

  @override
  Future<MvpCheckoutOperation> accept(
    MvpCheckoutInput input, {
    required String key,
  }) => _run(() => _checkout.accept(input, key: key));
  @override
  Future<MvpCheckoutOperation> operation(String id) =>
      _run(() => _checkout.operation(id));
}
