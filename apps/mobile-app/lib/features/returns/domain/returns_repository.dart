import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';

const returnReasons = {
  'DAMAGED_IN_TRANSIT': 'Hư hỏng khi vận chuyển',
  'WRONG_ITEM': 'Giao sai sản phẩm',
  'QUALITY_ISSUE': 'Vấn đề chất lượng',
  'OTHER': 'Lý do khác',
};

class ReturnLine {
  const ReturnLine({
    required this.id,
    required this.name,
    required this.variant,
    required this.maximum,
    this.price,
  });
  final String id, name, variant;
  final int maximum;

  /// Reference price; Care intake options do not carry one.
  final Money? price;
}

/// A request that was sent without a confirmed result.
class UnresolvedReturn {
  const UnresolvedReturn({required this.canRetry});

  /// Whether resending the identical request can still settle the result.
  final bool canRetry;
}

class ReturnUnresolvedException extends ApiException {
  const ReturnUnresolvedException(super.failure, {required this.canRetry});
  final bool canRetry;
}

class ReturnFormContext {
  const ReturnFormContext({
    required this.orderId,
    this.lines = const [],
    this.blockingMessage,
    this.address = '',
    this.collectsEvidenceAndBank = true,
    this.expiresAt,
    this.unresolved,
  });
  final String orderId, address;
  final String? blockingMessage;
  final List<ReturnLine> lines;

  /// Care takes no bank account and needs no evidence to open a request.
  final bool collectsEvidenceAndBank;
  final DateTime? expiresAt;
  final UnresolvedReturn? unresolved;

  ReturnFormContext locked(UnresolvedReturn value) => ReturnFormContext(
    orderId: orderId,
    address: address,
    collectsEvidenceAndBank: collectsEvidenceAndBank,
    unresolved: value,
  );
}

class ReturnDraft {
  const ReturnDraft({
    required this.orderId,
    required this.quantities,
    required this.reason,
    required this.details,
    this.evidenceFileIds = const [],
    this.bank = '',
    this.account = '',
    this.holder = '',
  });
  final String orderId, reason, details, bank, account, holder;

  /// Requested quantity by order line id.
  final Map<String, int> quantities;
  final List<String> evidenceFileIds;
}

class ReturnRefund {
  const ReturnRefund(this.status, this.amount);
  final String status;
  final Money amount;
  bool get confirmed => status == 'SUCCEEDED';
  bool get applies => status != 'NOT_REQUIRED';
  String get label =>
      const {
        'NOT_REQUIRED': 'Không cần hoàn tiền',
        'PENDING_APPROVAL': 'Chờ xác nhận điều kiện hoàn tiền',
        'APPROVED': 'Đã duyệt, chờ chuyển yêu cầu sang kế toán',
        'REQUESTED': 'Đang chờ kế toán duyệt',
        'PROCESSING': 'Kế toán đang xử lý hoàn tiền',
        'SUCCEEDED': 'Đã hoàn tiền',
        'FAILED': 'Hoàn tiền chưa thành công. Vui lòng liên hệ CSKH.',
      }[status] ??
      'Chưa xác định được tình trạng hoàn tiền.';
}

class ReturnCaseLine {
  const ReturnCaseLine(this.name, this.quantity);
  final String name;
  final int quantity;
}

class ReturnSupplement {
  const ReturnSupplement(this.message, this.time);
  final String message;
  final DateTime time;
}

class ReturnCase {
  const ReturnCase({
    required this.id,
    required this.number,
    required this.orderId,
    required this.status,
    required this.reason,
    required this.createdAt,
    this.revision = 1,
    this.refund,
    this.exchange = '',
    this.lines = const [],
    this.supplements = const [],
  });
  final String id, number, orderId, status, reason, exchange;
  final int revision;
  final ReturnRefund? refund;
  final List<ReturnCaseLine> lines;
  final List<ReturnSupplement> supplements;
  final DateTime createdAt;
  bool get needsInformation => status == 'NEEDS_INFORMATION';
  String get statusLabel =>
      const {
        'REQUESTED': 'Đã tiếp nhận yêu cầu',
        'NEEDS_INFORMATION': 'Cần bổ sung thông tin',
        'REVIEWING': 'Đang xem xét',
        'APPROVED': 'Đã duyệt',
        'PARTIALLY_APPROVED': 'Duyệt một phần',
        'REJECTED': 'Từ chối',
        'IN_FULFILLMENT': 'Đang xử lý hàng hoàn',
        'COMPLETED': 'Hoàn tất',
        'CLOSED': 'Đã đóng',
      }[status] ??
      'Trạng thái đang được cập nhật';
}

class ReturnCasePageData {
  const ReturnCasePageData({required this.items, this.hasMore = false});
  final List<ReturnCase> items;
  final bool hasMore;
}

abstract interface class ReturnsRepository {
  Future<ReturnFormContext> context(String orderId);

  /// Returns the id of the opened case.
  Future<String> create(ReturnDraft draft, {required String idempotencyKey});

  /// Resends the stored original request of an unresolved [create].
  Future<String> resume(String orderId);
  Future<ReturnCasePageData> cases({int page = 1});
  Future<ReturnCase> detail(String id);
  Future<void> supplement(
    ReturnCase value,
    String message, {
    required String idempotencyKey,
  });
}
