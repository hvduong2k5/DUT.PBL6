import 'package:intl/intl.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/care_request.dart';
import 'package:mobile_app/features/auth/domain/auth_models.dart';
import 'package:mobile_app/features/support/domain/support_repository.dart';

const _root = '/api/v1/care-api/tickets';
const _missing =
    'Yêu cầu hỗ trợ không tồn tại hoặc không thuộc tài khoản của bạn.';

const _categories = [
  SupportOption('ORDER', 'Đơn hàng', 'Đặt hàng, thay đổi hoặc hủy đơn'),
  SupportOption('PAYMENT', 'Thanh toán', 'Chuyển khoản, đối soát, hóa đơn'),
  SupportOption('SHIPPING', 'Vận chuyển', 'Giao hàng và theo dõi kiện hàng'),
  SupportOption(
    'PRODUCT_QUALITY',
    'Chất lượng sản phẩm',
    'Sản phẩm lỗi, hư hỏng hoặc chưa đúng mô tả',
  ),
  SupportOption(
    'RETURN_REFUND',
    'Đổi trả và hoàn tiền',
    'Điều kiện đổi trả và tiến độ hoàn tiền',
  ),
  SupportOption('ACCOUNT', 'Tài khoản', 'Đăng nhập và thông tin cá nhân'),
  SupportOption('OTHER', 'Khác', 'Tư vấn thức quà và câu hỏi khác'),
];

const _priorities = {
  'LOW': 'Ưu tiên thấp',
  'NORMAL': 'Ưu tiên bình thường',
  'HIGH': 'Ưu tiên cao',
  'URGENT': 'Khẩn cấp',
};

const _statuses = {
  'NEW': ('Đã tiếp nhận', 'Ban Tri Kỷ đã nhận yêu cầu của bạn.'),
  'TRIAGED': ('Đã phân loại', 'Yêu cầu đang chờ người phụ trách.'),
  'ASSIGNED': ('Đã có người phụ trách', 'Yêu cầu sắp được xử lý.'),
  'IN_PROGRESS': ('Đang xử lý', 'Ban Tri Kỷ đang xử lý yêu cầu.'),
  'WAITING_CUSTOMER': (
    'Chờ bạn phản hồi',
    'Ban Tri Kỷ cần thêm thông tin từ bạn.',
  ),
  'WAITING_INTERNAL': (
    'Đang phối hợp xử lý',
    'Yêu cầu đang được các bộ phận phối hợp kiểm tra.',
  ),
  'RESOLVED': (
    'Đã giải quyết',
    'Nếu vẫn cần hỗ trợ, bạn có thể phản hồi thêm.',
  ),
  'CLOSED': ('Đã đóng', 'Yêu cầu đã kết thúc trao đổi.'),
};

/// Customer tickets of the Care service, through Kong and Identity.
class RestSupportRepository implements SupportRepository {
  const RestSupportRepository(
    this._client, {
    required this.currentUser,
    required this.linkableOrders,
  });
  final ApiClient _client;
  final AuthUser? Function() currentUser;
  final Future<List<SupportLinkedOrder>> Function() linkableOrders;

  @override
  bool get requiresLogin => true;

  @override
  Future<SupportContext> context() async {
    final user = currentUser();
    var orders = const <SupportLinkedOrder>[];
    try {
      orders = await linkableOrders();
    } catch (_) {
      // Linking an order is optional; the question can still be sent.
    }
    return SupportContext(
      guest: false,
      customerName: user?.fullName ?? '',
      customerContact: [
        user?.phoneNumber,
        user?.email,
      ].whereType<String>().where((s) => s.isNotEmpty).join(' · '),
      subjects: _categories,
      priorities: const [],
      orders: orders,
      servicePromise:
          'Ban Tri Kỷ phản hồi ngay trong ứng dụng. Thời hạn mục tiêu được ghi trên từng yêu cầu.',
    );
  }

  @override
  Future<SupportTicketPageData> tickets({String? cursor}) => _care(() async {
    final json = await _client.getJson(
      _root,
      query: {'limit': 20, 'cursor': ?cursor},
    );
    return SupportTicketPageData(
      items: [
        for (final item in json['data'] as List)
          _summary(Map<String, dynamic>.from(item as Map)),
      ],
      nextCursor: (json['meta'] as Map?)?['next_cursor'] as String?,
    );
  });

  @override
  Future<String> create({
    required String subject,
    required String title,
    required String message,
    required String priority,
    required String orderId,
    required String idempotencyKey,
  }) => _care(() async {
    final json = await _client.postJson(
      _root,
      data: {
        'subject': title,
        'category': subject,
        'message': message,
        if (orderId.isNotEmpty) 'order_id': orderId,
      },
      headers: {'Idempotency-Key': idempotencyKey},
    );
    return (json['data'] as Map)['id'] as String;
  });

  @override
  Future<SupportTicket> ticket(String id) => _care(() async {
    final json = await _client.getJson(
      '$_root/${careId(id, notFound: _missing)}',
    );
    return _ticket(Map<String, dynamic>.from(json['data'] as Map));
  });

  @override
  Future<SupportMessage> reply(
    String id,
    String message, {
    required String idempotencyKey,
  }) => _care(() async {
    final json = await _client.postJson(
      '$_root/${careId(id, notFound: _missing)}/messages',
      data: {'content': message},
      headers: {'Idempotency-Key': idempotencyKey},
    );
    return _message(Map<String, dynamic>.from(json['data'] as Map));
  });

  Future<T> _care<T>(Future<T> Function() request) => careRequest(
    request,
    topic: 'hỗ trợ',
    notFound: _missing,
    conflict: 'Yêu cầu hỗ trợ đã thay đổi hoặc đã đóng. Vui lòng tải lại.',
  );

  static String _category(Object? code) =>
      _categories.where((c) => c.code == code).firstOrNull?.label ?? 'Khác';

  static (String, String) _status(Object? code) =>
      _statuses[code] ?? ('Đang cập nhật', '');

  static SupportTicketSummary _summary(Map<String, dynamic> json) =>
      SupportTicketSummary(
        id: json['id'] as String,
        number: json['code'] as String,
        title: json['subject'] as String,
        subject: _category(json['category']),
        status: _status(json['status']).$1,
        updatedAt: DateTime.parse(json['updated_at'] as String),
      );

  static SupportTicket _ticket(Map<String, dynamic> json) {
    final (status, description) = _status(json['status']);
    final due = DateTime.tryParse(
      json['first_response_due_at'] as String? ?? '',
    );
    final order = json['order_id'] as String? ?? '';
    return SupportTicket(
      id: json['id'] as String,
      number: json['code'] as String,
      title: json['subject'] as String,
      subject: _category(json['category']),
      status: status,
      description: description,
      priority: _priorities[json['priority']] ?? '',
      promise: due == null
          ? ''
          : 'Mục tiêu phản hồi đầu tiên: ${DateFormat('dd/MM/yyyy HH:mm').format(due.toLocal())}',
      assignee: '',
      canReply: json['status'] != 'CLOSED',
      order: order.isEmpty ? null : SupportLinkedOrder(order, '', '', ''),
      messages: [
        for (final item in json['messages'] as List? ?? const [])
          _message(Map<String, dynamic>.from(item as Map)),
      ],
    );
  }

  static SupportMessage _message(Map<String, dynamic> json) {
    final role = json['sender_type'] as String;
    final files = (json['file_ids'] as List? ?? const []).length;
    return SupportMessage(
      id: json['id'] as String,
      role: role,
      sender: switch (role) {
        'CUSTOMER' => 'Bạn',
        'STAFF' => 'Ban Tri Kỷ',
        _ => 'Hệ thống',
      },
      message: json['content'] as String,
      time: DateTime.parse(json['created_at'] as String),
      attachments: [if (files > 0) 'Có $files tệp đính kèm'],
    );
  }
}
