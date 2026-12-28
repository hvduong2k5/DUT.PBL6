import 'dart:convert';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/network/care_request.dart';
import 'package:mobile_app/features/returns/data/return_intake_store.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';

const _root = '/api/v1/care-returns-api/returns';
const _missing =
    'Hồ sơ đổi trả không tồn tại hoặc không thuộc tài khoản của bạn.';
const _missingOrder =
    'Không tìm thấy đơn hàng đủ điều kiện đổi trả. Kiểm tra đơn hoặc liên hệ hỗ trợ.';
const _missingHistory =
    'Chưa thể tra cứu yêu cầu của đơn này. Vui lòng liên hệ hỗ trợ.';
const _maxNoteBytes = 2000;

const _exchangeLabels = {
  'PICKUP_PENDING': 'Đang sắp xếp thu hồi hàng',
  'AWAITING_INSPECTION': 'Chờ kho nhận và kiểm tra hàng',
  'REVIEW_REQUIRED': 'Kho cần đối chiếu tình trạng hoặc số lượng hàng trả',
  'QA_PACKED': 'Kho đã đóng gói sản phẩm thay thế',
  'QA_DISPATCHED': 'Kho đã bàn giao sản phẩm thay thế',
  'QA_RECEIVED': 'Đổi hàng hoàn tất',
  'INSPECTED': 'Kho đã kiểm tra đủ số lượng, chưa gửi hàng thay thế',
};

/// Customer return cases of the Care service, through Kong and Identity.
///
/// An intake can be committed even when its reply is lost. The original command
/// and key are therefore stored first, and only that pair may be sent again.
class RestReturnsRepository implements ReturnsRepository {
  const RestReturnsRepository(
    this._client, {
    required this.customerId,
    required this.store,
    required this.scope,
  });
  final ApiClient _client;
  final String? Function() customerId;
  final ReturnIntakeStore store;
  final String scope;

  String _owner() {
    final owner = customerId();
    if (owner == null || owner.isEmpty) {
      throw const ApiException(
        Failure(
          kind: FailureKind.unauthenticated,
          message: 'Đăng nhập để quản lý hồ sơ đổi trả.',
        ),
      );
    }
    return owner;
  }

  Future<T> _care<T>(
    Future<T> Function() request, {
    String notFound = _missing,
  }) => careRequest(
    request,
    topic: 'đổi trả',
    notFound: notFound,
    conflict:
        'Thông tin hoặc thời hạn đổi trả đã thay đổi. Hãy tải lại hoặc liên hệ hỗ trợ.',
  );

  /// Lookups take a typed id, so a wrong one is reported as such.
  static String _lookupId(String value) {
    final id = value.trim().toLowerCase();
    if (isCareId(id)) return id;
    throw const ApiException(
      Failure(
        kind: FailureKind.validation,
        message: 'Mã đơn hàng chưa đúng. Mở từ chi tiết đơn để điền sẵn mã.',
      ),
    );
  }

  @override
  Future<ReturnOptions> options(String orderId) async {
    _owner();
    final order = _lookupId(orderId);
    return _care(() async {
      final data =
          (await _client.getJson('$_root/orders/$order/intake-options'))['data']
              as Map;
      if (data['order_id'] != order) {
        throw const FormatException('Return options order mismatch');
      }
      return ReturnOptions(
        orderId: order,
        capturedAt: DateTime.parse(data['captured_at'] as String),
        eligibleUntil: DateTime.parse(data['eligibility_expires_at'] as String),
        maxLines: data['max_requested_lines'] as int,
        maxFiles: data['max_evidence_files'] as int,
        lines: [
          for (final line in (data['lines'] as List).cast<Map>())
            ReturnOptionLine(
              name: _lineName(line),
              sku: line['sku'] as String,
              purchased: line['purchased_quantity'] as int,
              available: line['order_reported_available_quantity'] as int,
            ),
        ],
      );
    }, notFound: _missingOrder);
  }

  @override
  Future<ReturnIntakeHistory> intakes(String orderId, {String? after}) async {
    _owner();
    final order = _lookupId(orderId);
    return _care(() async {
      final data =
          (await _client.getJson(
                '$_root/orders/$order/intakes',
                query: {'after_intake_id': ?after},
              ))['data']
              as Map;
      if (data['order_id'] != order) {
        throw const FormatException('Return intakes order mismatch');
      }
      return ReturnIntakeHistory(
        orderId: order,
        observedAt: DateTime.parse(data['observed_at'] as String),
        items: [
          for (final item in (data['items'] as List).cast<Map>()) _intake(item),
        ],
        nextAfter: data['has_more'] as bool
            ? data['next_after_intake_id'] as String
            : null,
      );
    }, notFound: _missingHistory);
  }

  static ReturnIntakeRecord _intake(Map item) {
    final state = ReturnIntakeState.values
        .where((value) => value.code == item['local_state'])
        .firstOrNull;
    final committed = state == ReturnIntakeState.committed;
    if (state == null || committed && item['case_id'] != item['intake_id']) {
      throw const FormatException('Unknown return intake record');
    }
    return ReturnIntakeRecord(
      state: state,
      createdAt: DateTime.parse(item['created_at'] as String),
      caseId: committed ? item['case_id'] as String : null,
    );
  }

  static String _lineName(Map line) {
    final name = line['product_name'] as String;
    return name.isEmpty ? line['sku'] as String : name;
  }

  @override
  Future<ReturnFormContext> context(String orderId) => _care(() async {
    final owner = _owner(),
        order = careId(orderId.toLowerCase(), notFound: _missingOrder);
    final stored = await store.read(owner, scope, order);
    if (stored != null) {
      return ReturnFormContext(
        orderId: order,
        collectsEvidenceAndBank: false,
        unresolved: UnresolvedReturn(canRetry: stored.canRetry),
      );
    }
    final history =
        (await _client.getJson('$_root/orders/$order/intakes'))['data'] as Map;
    if ((history['items'] as List).isNotEmpty || history['has_more'] == true) {
      return ReturnFormContext(
        orderId: order,
        collectsEvidenceAndBank: false,
        blockingMessage:
            'Đơn này đã có yêu cầu đổi trả. Xem tiến độ trong Hồ sơ hậu mãi hoặc liên hệ hỗ trợ.',
      );
    }
    final data =
        (await _client.getJson('$_root/orders/$order/intake-options'))['data']
            as Map;
    if (data['order_id'] != order) {
      throw const FormatException('Return options order mismatch');
    }
    final fresh = DateTime.parse(
      data['captured_at'] as String,
    ).add(const Duration(minutes: 3));
    final eligible = DateTime.parse(data['eligibility_expires_at'] as String);
    return ReturnFormContext(
      orderId: order,
      collectsEvidenceAndBank: false,
      expiresAt: eligible.isBefore(fresh) ? eligible : fresh,
      lines: [
        for (final line in (data['lines'] as List).cast<Map>())
          ReturnLine(
            id: line['order_line_id'] as String,
            name: _lineName(line),
            variant: line['sku'] as String,
            maximum: line['order_reported_available_quantity'] as int,
          ),
      ],
    );
  }, notFound: _missingOrder);

  @override
  Future<String> create(
    ReturnDraft draft, {
    required String idempotencyKey,
  }) async {
    final owner = _owner(),
        order = careId(draft.orderId, notFound: _missingOrder);
    if (utf8.encode(draft.details).length > _maxNoteBytes) {
      throw const ApiException(
        Failure(
          kind: FailureKind.validation,
          message: 'Mô tả tình trạng quá dài. Vui lòng rút gọn nội dung.',
        ),
      );
    }
    final body = <String, dynamic>{
      'order_id': order,
      'requested_resolution': draft.resolution.code,
      'reason_code': draft.reason,
      'customer_note': draft.details,
      'lines': [
        for (final line in draft.quantities.entries)
          {'order_line_id': line.key, 'quantity': line.value},
      ],
      'evidence_file_ids': draft.evidenceFileIds,
    };
    final ReturnIntakeCommand? stored;
    var command = ReturnIntakeCommand(
      owner: owner,
      scope: scope,
      orderId: order,
      key: idempotencyKey,
      body: body,
    );
    try {
      stored = await store.read(owner, scope, order);
      if (stored == null) await store.write(command);
    } catch (_) {
      throw const ApiException(
        Failure(
          kind: FailureKind.unknown,
          message:
              'Chưa thể lưu yêu cầu an toàn trên thiết bị nên chưa gửi. Vui lòng thử lại.',
        ),
      );
    }
    if (stored != null) {
      if (jsonEncode(stored.body) != jsonEncode(body)) {
        throw _unresolved(FailureKind.conflict, stored.canRetry);
      }
      command = stored;
    }
    return _send(command);
  }

  @override
  Future<String> resume(String orderId) async {
    final stored = await store.read(_owner(), scope, orderId);
    if (stored == null) {
      throw const ApiException(
        Failure(
          kind: FailureKind.notFound,
          message: 'Không còn yêu cầu nào chờ gửi lại. Hãy tải lại trang.',
        ),
      );
    }
    return _send(stored);
  }

  Future<String> _send(ReturnIntakeCommand command) async {
    if (!command.canRetry) throw _unresolved(FailureKind.conflict, false);
    final String caseId;
    try {
      final data =
          (await _client.postJson(
                '$_root/intakes',
                data: command.body,
                headers: {'Idempotency-Key': command.key},
              ))['data']
              as Map;
      caseId = data['case_id'] as String;
      if (data['order_id'] != command.orderId || !isCareId(caseId)) {
        throw const FormatException('Return receipt mismatch');
      }
    } on ApiException catch (error) {
      final kind = error.failure.kind;
      final canRetry = !const {
        FailureKind.validation,
        FailureKind.forbidden,
        FailureKind.notFound,
        FailureKind.conflict,
        FailureKind.expired,
      }.contains(kind);
      if (!canRetry) await store.write(command.rejected());
      throw _unresolved(kind, canRetry);
    } catch (_) {
      throw _unresolved(FailureKind.unknown, true);
    }
    try {
      await store.clear(command.owner, command.scope, command.orderId);
    } catch (_) {
      // Replaying the same key later returns this same case.
    }
    return caseId;
  }

  static ReturnUnresolvedException _unresolved(
    FailureKind kind,
    bool canRetry,
  ) => ReturnUnresolvedException(
    Failure(
      kind: kind,
      message: canRetry
          ? 'Chưa xác nhận được kết quả gửi yêu cầu. Chỉ gửi lại đúng yêu cầu ban đầu hoặc liên hệ hỗ trợ.'
          : 'Yêu cầu đã gửi cần được đối chiếu. Vui lòng liên hệ hỗ trợ, không tạo yêu cầu thay thế.',
    ),
    canRetry: canRetry,
  );

  @override
  Future<ReturnCasePageData> cases({int page = 1}) => _care(() async {
    const pageSize = 20;
    final json = await _client.getJson(
      _root,
      query: {'page': page, 'pageSize': pageSize},
    );
    return ReturnCasePageData(
      items: [
        for (final item in json['items'] as List)
          _case(Map<String, dynamic>.from(item as Map)),
      ],
      hasMore: page * pageSize < (json['total'] as int),
    );
  });

  @override
  Future<ReturnCase> detail(String id) => _care(
    () async => _case(
      await _client.getJson('$_root/${careId(id, notFound: _missing)}'),
    ),
  );

  @override
  Future<void> supplement(
    ReturnCase value,
    String message, {
    required String idempotencyKey,
  }) => _care(
    () => _client.postJson(
      '$_root/${careId(value.id, notFound: _missing)}/supplements',
      data: {
        'expected_revision': value.revision,
        'message': message,
        'fileIds': <String>[],
      },
      headers: {'Idempotency-Key': idempotencyKey},
    ),
  );

  static ReturnCase _case(Map<String, dynamic> json) {
    final refund = json['refund'] as Map?;
    return ReturnCase(
      id: json['case_id'] as String,
      number: json['case_number'] as String,
      orderId: json['order_id'] as String,
      status: json['status'] as String,
      revision: json['revision'] as int,
      reason: json['customer_note'] as String? ?? '',
      createdAt: DateTime.parse(json['created_at'] as String),
      exchange: json['requested_resolution'] == 'EXCHANGE_SAME_SKU'
          ? _exchangeLabels[json['exchange_status']] ??
                'Đổi cùng sản phẩm và quy cách'
          : '',
      refund: refund == null
          ? null
          : ReturnRefund(
              refund['status'] as String,
              Money.vnd(refund['amount_minor'] as int),
            ),
      lines: [
        for (final line in (json['lines'] as List? ?? const []).cast<Map>())
          ReturnCaseLine(
            line['product_name'] as String,
            line['requested_quantity'] as int,
          ),
      ],
      supplements: [
        for (final item
            in (json['supplements'] as List? ?? const []).cast<Map>())
          ReturnSupplement(
            (item['message'] as String?)?.isNotEmpty == true
                ? item['message'] as String
                : 'Đã bổ sung bằng chứng',
            DateTime.parse(item['occurredAt'] as String),
          ),
      ],
    );
  }
}
