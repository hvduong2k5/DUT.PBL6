import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/voucher_code.dart';

class RestMvpPurchaseRepository implements MvpPurchaseRepository {
  const RestMvpPurchaseRepository(this._client);
  final ApiClient _client;

  @override
  Future<MvpCart> cart() async =>
      MvpCart.fromJson(await _client.getJson('/api/v1/cart'));

  @override
  Future<List<MvpSavedAddress>> savedAddresses() async => List.unmodifiable(
    (await _client.getJsonList(
      '/api/v1/profile/addresses',
    )).map(MvpSavedAddress.fromJson),
  );

  @override
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) async {
    if (addressId.trim().isEmpty) {
      throw ArgumentError('Quote requires a saved address');
    }
    final quote = await quoteFor(
      cartRevision: cartRevision,
      destination: {'shipping_address_id': addressId},
      voucherCode: voucherCode,
      paymentMethod: paymentMethod,
    );
    if (quote.sourceAddressId != null && quote.sourceAddressId != addressId) {
      throw const FormatException('Quote does not match requested context');
    }
    return quote;
  }

  /// [destination] names either a saved address or a typed one, never both.
  Future<MvpQuote> quoteFor({
    required int cartRevision,
    required Map<String, dynamic> destination,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) async {
    if (cartRevision < 0) {
      throw ArgumentError('Quote requires cart revision');
    }
    final voucher = normalizeVoucher(voucherCode);
    final quote = MvpQuote.fromJson(
      await _client.postJson(
        '/api/v1/checkout/quote',
        headers: mvpCustomerHeaders,
        data: {
          'cart_revision': cartRevision,
          'payment_method': paymentMethod.apiValue,
          ...destination,
          'voucher_code': ?voucher,
        },
      ),
    );
    if (quote.cartRevision != cartRevision ||
        quote.paymentMethod != paymentMethod.apiValue ||
        quote.voucherCode != voucher ||
        !quote.addsUp) {
      throw const FormatException('Quote does not match requested context');
    }
    return quote;
  }
}
