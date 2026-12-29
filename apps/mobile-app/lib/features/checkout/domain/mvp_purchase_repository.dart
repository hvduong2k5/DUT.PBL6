import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';

abstract interface class MvpPurchaseRepository {
  Future<MvpCart> cart();
  Future<List<MvpSavedAddress>> savedAddresses();

  /// Any [voucherCode] is checked and priced by the server.
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  });
}
