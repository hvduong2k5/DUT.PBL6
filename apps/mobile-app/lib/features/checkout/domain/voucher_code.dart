import 'package:mobile_app/core/error/failures.dart';

/// The code as Order stores it, or `null` when nothing was typed.
String? normalizeVoucher(String? raw) {
  final code = raw?.trim().toUpperCase() ?? '';
  return code.isEmpty ? null : code;
}

bool isVoucherCode(String code) => RegExp(r'^[A-Z0-9_-]{3,50}$').hasMatch(code);

const malformedVoucherMessage =
    'Mã ưu đãi gồm 3 đến 50 ký tự: chữ không dấu, số, dấu - hoặc _.';

/// Whether [failure] is about the code itself, not the cart or the address.
bool isVoucherFailure(Failure failure) => const {
  'VOUCHER_NOT_APPLICABLE',
  'INVALID_VOUCHER_INPUT',
  'VOUCHER_FEATURE_DISABLED',
  'ZERO_PAYMENT_NOT_SUPPORTED',
  'PROMOTION_UNAVAILABLE',
  'INVALID_PROMOTION_PROOF',
}.contains(failure.code);
