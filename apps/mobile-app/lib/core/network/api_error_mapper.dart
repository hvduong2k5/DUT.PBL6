import 'package:dio/dio.dart';
import 'package:mobile_app/core/error/failures.dart';

abstract final class ApiErrorMapper {
  static Failure fromDio(DioException error) {
    if (error.type == DioExceptionType.connectionTimeout ||
        error.type == DioExceptionType.sendTimeout ||
        error.type == DioExceptionType.receiveTimeout) {
      return const Failure(
        kind: FailureKind.timeout,
        message: 'Kết nối quá lâu. Vui lòng thử lại.',
      );
    }
    if (error.type == DioExceptionType.connectionError) {
      return const Failure(
        kind: FailureKind.network,
        message: 'Không có kết nối mạng. Kiểm tra kết nối và thử lại.',
      );
    }
    final status = error.response?.statusCode;
    final body = error.response?.data;
    final data = body is Map
        ? Map<String, dynamic>.from(body)
        : <String, dynamic>{};
    final fields = <String, String>{};
    if (data['details'] case final Map details) {
      for (final entry in details.entries) {
        fields[entry.key.toString()] = entry.value.toString();
      }
    }
    if (data['errors'] case final List errors) {
      for (final error in errors.whereType<Map>()) {
        if (error['field'] is String && error['message'] is String) {
          fields[error['field'] as String] = error['message'] as String;
        }
      }
    }
    final nested = data['error'];
    final code =
        (data['code'] ??
                data['error_code'] ??
                (nested is Map ? nested['code'] : null))
            ?.toString();
    final message =
        data['message'] as String? ?? data['user_message'] as String?;
    return Failure(
      kind: _kindForStatus(status),
      message: message == null || _genericMessages.contains(message)
          ? _codeMessages[code] ?? _defaultMessage(status)
          : message,
      code: code,
      domain: data['domain'] as String?,
      fieldErrors: fields,
      requestId: data['requestId'] as String?,
      retryAfterSeconds: data['retryAfterSeconds'] as int?,
      operationId: data['operation_id'] as String?,
    );
  }

  /// Order and Profile answer every failure with one of these sentences.
  static const _genericMessages = {
    'The guest request could not be completed.',
    'Access denied',
  };
  static const _codeMessages = {
    'CUSTOMER_VERIFICATION_REQUIRED':
        'Tài khoản cần hoàn thiện hồ sơ (lưu số điện thoại) trước khi mua hàng.',
    'INSUFFICIENT_STOCK':
        'Một sản phẩm trong giỏ không đủ tồn kho. Vui lòng kiểm tra lại giỏ.',
    'SKU_NOT_AVAILABLE':
        'Một sản phẩm trong giỏ không còn bán. Vui lòng kiểm tra lại giỏ.',
    'CART_CHANGED': 'Giỏ hàng đã thay đổi. Vui lòng lấy báo giá mới.',
    'CART_UNAVAILABLE':
        'Giỏ hàng tạm thời không truy cập được. Vui lòng thử lại sau.',
    'PRICE_CHANGED': 'Giá sản phẩm vừa thay đổi. Vui lòng kiểm tra tổng tiền.',
    'QUOTE_EXPIRED': 'Báo giá đã hết hạn. Vui lòng lấy báo giá mới.',
    'INVALID_ADDRESS':
        'Thông tin giao hàng chưa hợp lệ. Kiểm tra họ tên, số điện thoại và địa chỉ.',
    'INVALID_ADMINISTRATIVE_UNIT':
        'Phường/Xã chưa khớp với Tỉnh/Thành phố đã chọn.',
    'GUEST_SESSIONS_DISABLED':
        'Cửa hàng đang tạm ngừng nhận đơn không đăng nhập. Vui lòng đăng nhập để tiếp tục.',
    'GUEST_CART_DISABLED':
        'Cửa hàng đang tạm ngừng nhận đơn không đăng nhập. Vui lòng đăng nhập để tiếp tục.',
    // Order switches each payment method on for visitors separately.
    'GUEST_CHECKOUT_DISABLED':
        'Cửa hàng đang tạm ngừng nhận đơn theo cách thanh toán này khi chưa đăng nhập. Chọn cách khác hoặc đăng nhập để tiếp tục.',
    'COD_NOT_AVAILABLE':
        'Cửa hàng chưa nhận thanh toán khi nhận hàng cho đơn này. Vui lòng chọn chuyển khoản VietQR.',
    'GUEST_RATE_LIMITED':
        'Mạng này vừa mở quá nhiều phiên mua hàng. Vui lòng chờ ít phút hoặc đăng nhập.',
    'GUEST_SESSION_UNAVAILABLE':
        'Chưa mở được phiên mua hàng. Vui lòng thử lại sau.',
    'GUEST_LIMIT_UNAVAILABLE':
        'Chưa mở được phiên mua hàng. Vui lòng thử lại sau.',
    'GUEST_PENDING_ORDER_LIMIT':
        'Bạn đang có quá nhiều đơn chờ thanh toán. Hoàn tất các đơn đó rồi đặt tiếp.',
    'GUEST_PAYMENT_ACCESS_UNAVAILABLE':
        'Chưa mở được thông tin thanh toán của đơn. Vui lòng thử lại sau ít phút.',
    'SHIPPING_PROVIDER_UNAVAILABLE':
        'Chưa thể tính phí vận chuyển lúc này. Vui lòng thử lại sau.',
    // Order gives one code for every reason a voucher does not fit.
    'VOUCHER_NOT_APPLICABLE':
        'Mã này không áp dụng được cho đơn hàng. Mã có thể không tồn tại, đã hết hạn, hết lượt hoặc đơn chưa đạt giá trị tối thiểu.',
    'INVALID_VOUCHER_INPUT':
        'Mã ưu đãi chỉ dùng được khi đăng nhập và thanh toán bằng VietQR.',
    'VOUCHER_FEATURE_DISABLED':
        'Cửa hàng hiện chưa nhận mã ưu đãi khi đặt hàng.',
    'ZERO_PAYMENT_NOT_SUPPORTED':
        'Mã này đưa tổng tiền về 0đ nên chưa dùng được cho đơn hàng.',
    'PROMOTION_UNAVAILABLE':
        'Chưa kiểm tra được mã ưu đãi. Vui lòng thử lại hoặc gỡ mã để đặt hàng.',
    'INVALID_PROMOTION_PROOF':
        'Chưa kiểm tra được mã ưu đãi. Vui lòng thử lại hoặc gỡ mã để đặt hàng.',
  };

  static String? messageOf(String code) => _codeMessages[code];

  static FailureKind _kindForStatus(int? status) => switch (status) {
    400 || 422 => FailureKind.validation,
    401 => FailureKind.unauthenticated,
    403 => FailureKind.forbidden,
    404 => FailureKind.notFound,
    409 => FailureKind.conflict,
    410 => FailureKind.expired,
    429 => FailureKind.rateLimited,
    int value when value >= 500 => FailureKind.server,
    _ => FailureKind.unknown,
  };

  static String _defaultMessage(int? status) => switch (status) {
    400 || 422 => 'Thông tin chưa hợp lệ. Vui lòng kiểm tra lại.',
    401 => 'Phiên đăng nhập đã hết hạn.',
    403 => 'Bạn không có quyền thực hiện thao tác này.',
    404 => 'Không tìm thấy dữ liệu yêu cầu.',
    409 => 'Dữ liệu đã thay đổi. Vui lòng tải lại.',
    410 => 'Liên kết đã hết hạn. Vui lòng gửi yêu cầu mới.',
    429 => 'Bạn thao tác quá nhanh. Vui lòng chờ rồi thử lại.',
    int value when value >= 500 => 'Hệ thống đang bận. Vui lòng thử lại sau.',
    _ => 'Đã xảy ra lỗi. Vui lòng thử lại.',
  };
}
