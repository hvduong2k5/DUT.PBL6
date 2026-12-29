import 'dart:convert';
import 'dart:math';
import 'package:uuid/uuid.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_error_mapper.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/cart/domain/cart_repository.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/voucher_code.dart';
import 'package:mobile_app/features/promotions/domain/promotions_repository.dart';

// Explicit local-only fixtures, never a fallback for a failing remote quote.
class LocalMvpPurchaseRepository implements MvpPurchaseRepository {
  LocalMvpPurchaseRepository(
    this._cart,
    this._authenticated, {
    DateTime Function()? now,
    String? Function()? principal,
    this._vouchers,
    this._signedIn,
  }) : _now = now ?? DateTime.now,
       _principal = principal ?? (() => 'local-fixture');
  final CartRepository _cart;
  final bool Function() _authenticated;
  final DateTime Function() _now;
  final String? Function() _principal;
  final Future<List<Voucher>> Function()? _vouchers;
  final bool Function()? _signedIn;
  final _issued = <String, ({String? owner, MvpQuote quote})>{};

  MvpQuote issuedQuote(String id) {
    _authorize();
    final entry = _issued[id];
    if (entry == null || entry.owner != _principal()) {
      throw const ApiException(
        Failure(kind: FailureKind.notFound, message: 'Không tìm thấy báo giá.'),
      );
    }
    return entry.quote;
  }

  int _revision = 0;
  String? _fingerprint;
  static const addressId = '11111111-1111-4111-8111-111111111111';

  void _authorize() {
    if (!_authenticated()) {
      throw const ApiException(
        Failure(
          kind: FailureKind.unauthenticated,
          message: 'Vui lòng đăng nhập để xem báo giá.',
        ),
      );
    }
  }

  Map<String, dynamic> _item(CartLine line) => {
    'item_id': line.itemId,
    'sku_code': line.variant.sku,
    'product_name': '${line.product.name} · ${line.variant.name}',
    'quantity': line.quantity,
    'unit_price': int.parse(line.variant.price.units.toString()),
  };

  @override
  Future<MvpCart> cart() async {
    _authorize();
    final value = await _cart.getCart();
    _authorize();
    final items = value.items.map(_item).toList();
    final fingerprint = jsonEncode(items);
    if (fingerprint != _fingerprint) {
      _fingerprint = fingerprint;
      _revision++;
    }
    return MvpCart.fromJson({'revision': _revision, 'items': items});
  }

  @override
  Future<List<MvpSavedAddress>> savedAddresses() async {
    _authorize();
    return [
      MvpSavedAddress.fromJson({
        'id': addressId,
        'recipient_name': 'Người nhận thử nghiệm',
        'phone_number': '0900000000',
        'street_address': 'Đường mẫu — dữ liệu local',
        'province_code': '01',
        'ward_code': '00001',
        'province_name': 'Tỉnh mẫu (local)',
        'ward_name': 'Phường mẫu (local)',
        'version': 1,
        'is_default': true,
      }),
    ];
  }

  /// Refuses codes for the same reasons Order does.
  Future<Voucher?> _voucher(
    String? code,
    int subtotal,
    PaymentMethod method,
  ) async {
    if (code == null) return null;
    Never refuse(String reason) => throw ApiException(
      Failure(
        kind: FailureKind.validation,
        code: reason,
        message: ApiErrorMapper.messageOf(reason)!,
      ),
    );
    if (_vouchers == null) refuse('VOUCHER_FEATURE_DISABLED');
    if (!(_signedIn?.call() ?? true) || method != PaymentMethod.vietqr) {
      refuse('INVALID_VOUCHER_INPUT');
    }
    final voucher = (await _vouchers())
        .where(
          (v) =>
              v.code == code &&
              v.minimum <= subtotal &&
              v.expiresAt.isAfter(_now()),
        )
        .firstOrNull;
    return voucher ?? refuse('VOUCHER_NOT_APPLICABLE');
  }

  @override
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) async {
    final current = await cart();
    final lines = (await _cart.getCart()).items;
    _authorize();
    if (addressId != LocalMvpPurchaseRepository.addressId ||
        cartRevision != current.revision ||
        lines.isEmpty ||
        lines.any((l) => !l.product.inStock || l.variant.stock < l.quantity)) {
      throw const ApiException(
        Failure(
          kind: FailureKind.conflict,
          message:
              'Giỏ hoặc địa chỉ đã thay đổi. Vui lòng tải lại để xem báo giá mới.',
        ),
      );
    }
    final subtotal = lines.fold<int>(
      0,
      (sum, l) => sum + int.parse(l.subtotal.units.toString()),
    );
    final voucher = await _voucher(
      normalizeVoucher(voucherCode),
      subtotal,
      paymentMethod,
    );
    const shippingFee = 15000;
    final freeShipping = voucher?.type == 'FREESHIP';
    final discount = voucher == null
        ? 0
        : [
            voucher.type == 'PERCENTAGE'
                ? subtotal * voucher.value ~/ 100
                : voucher.value,
            ?voucher.maximum,
            freeShipping ? shippingFee : subtotal,
          ].reduce(min);
    final expiry = _now()
        .toUtc()
        .add(const Duration(minutes: 2))
        .toIso8601String();
    final quote = MvpQuote.fromJson({
      'quote_id': const Uuid().v4(),
      'cart_revision': cartRevision,
      'payment_method': paymentMethod.apiValue,
      'source_address_id': addressId,
      'source_address_version': 1,
      'items': lines.map(_item).toList(),
      'address': {
        'recipient_name': 'Người nhận thử nghiệm',
        'phone': '0900000000',
        'street': 'Đường mẫu — dữ liệu local',
        'province_code': '01',
        'ward_code': '00001',
      },
      'catalog_snapshot_id': 'LOCAL-CATALOG',
      'shipping_quote_reference': 'LOCAL-SHIPPING',
      'subtotal': subtotal,
      'shipping_fee': shippingFee,
      'voucher_code': voucher?.code,
      'merchandise_discount': freeShipping ? 0 : discount,
      'shipping_discount': freeShipping ? discount : 0,
      'final_amount': subtotal + shippingFee - discount,
      'expires_at': expiry,
      'catalog_expires_at': expiry,
      'shipping_expires_at': expiry,
    });
    _issued[quote.id] = (owner: _principal(), quote: quote);
    return quote;
  }
}
