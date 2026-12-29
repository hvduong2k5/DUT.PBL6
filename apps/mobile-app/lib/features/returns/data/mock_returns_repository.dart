import 'package:uuid/uuid.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/orders/data/local_mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/domain/order_models.dart';
import 'package:mobile_app/features/orders/domain/orders_repository.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';

class MockReturnsRepository implements ReturnsRepository {
  MockReturnsRepository(this._orders, this._customerId, {this.mvpOrders});
  final OrdersRepository _orders;

  /// Orders placed through the MVP checkout; they use the Care-style form.
  final LocalMvpOrdersRepository? mvpOrders;
  final String? Function() _customerId;
  final Map<String, ReturnCase> _cases = {};
  final Map<String, String> _owners = {}, _requests = {};
  final Map<String, List<ReturnLine>> _lines = {};
  final Map<String, int> _claimed = {};
  String _owner() {
    final owner = _customerId();
    if (owner == null) {
      throw const ApiException(
        Failure(
          kind: FailureKind.unauthenticated,
          message: 'Đăng nhập để quản lý hồ sơ hậu mãi.',
        ),
      );
    }
    _seed(owner);
    return owner;
  }

  /// Two sample cases per customer so local mode can show progress states.
  void _seed(String owner) {
    if (_cases.containsKey('LOCAL-RET-$owner-1')) return;
    final orderId = mvpOrders == null
        ? 'OM-8874'
        : LocalMvpOrdersRepository.sampleOrderId(owner);
    for (final sample in [
      ReturnCase(
        id: 'LOCAL-RET-$owner-1',
        number: 'RT-MAU-0001',
        orderId: orderId,
        status: 'NEEDS_INFORMATION',
        reason: 'Hộp bánh bị ẩm ở một góc khi nhận hàng.',
        refund: ReturnRefund('PENDING_APPROVAL', Money.vnd(110000)),
        lines: const [ReturnCaseLine('Kẹo Mè Xửng Dẻo', 1)],
        createdAt: DateTime.now().subtract(const Duration(days: 1)),
      ),
      ReturnCase(
        id: 'LOCAL-RET-$owner-2',
        number: 'RT-MAU-0002',
        orderId: orderId,
        status: 'COMPLETED',
        reason: 'Giao nhầm quy cách so với đơn đã đặt.',
        refund: ReturnRefund('SUCCEEDED', Money.vnd(110000)),
        lines: const [ReturnCaseLine('Kẹo Mè Xửng Dẻo', 1)],
        createdAt: DateTime.now().subtract(const Duration(days: 12)),
      ),
    ]) {
      _cases[sample.id] = sample;
      _owners[sample.id] = owner;
    }
  }

  @override
  Future<ReturnFormContext> context(String orderId) async {
    final owner = _owner();
    final mvp = Uuid.isValidUUID(fromString: orderId) ? mvpOrders : null;
    final order = mvp == null
        ? await _orders.order(orderId)
        : await _mvpOrder(mvp, orderId);
    if (order.status != OrderStatus.delivered) {
      return ReturnFormContext(
        orderId: order.id,
        collectsEvidenceAndBank: mvp == null,
        blockingMessage:
            'Đơn chưa đủ điều kiện tạo yêu cầu đổi trả. Vui lòng liên hệ hỗ trợ.',
      );
    }
    final key = '$owner:$orderId';
    final lines = _lines.putIfAbsent(
      key,
      () => order.items
          .map(
            (item) => ReturnLine(
              id: 'LOCAL-LINE-${const Uuid().v4()}',
              name: item.name,
              variant: item.variantName,
              maximum: item.quantity,
              price: item.price,
            ),
          )
          .toList(),
    );
    return ReturnFormContext(
      orderId: orderId,
      collectsEvidenceAndBank: mvp == null,
      address: order.address,
      lines: lines
          .map(
            (line) => ReturnLine(
              id: line.id,
              name: line.name,
              variant: line.variant,
              maximum: line.maximum - (_claimed[line.id] ?? 0),
              price: line.price,
            ),
          )
          .where((l) => l.maximum > 0)
          .toList(),
    );
  }

  @override
  Future<ReturnOptions> options(String orderId) async {
    final ctx = await context(orderId);
    if (ctx.blockingMessage case final message?) {
      throw ApiException(Failure(kind: FailureKind.conflict, message: message));
    }
    final now = DateTime.now();
    return ReturnOptions(
      orderId: orderId,
      capturedAt: now,
      eligibleUntil: now.add(const Duration(days: 7)),
      maxLines: maxReturnLines,
      maxFiles: 6,
      lines: [
        for (final line in ctx.lines)
          ReturnOptionLine(
            name: line.name,
            sku: line.variant,
            purchased: line.maximum + (_claimed[line.id] ?? 0),
            available: line.maximum,
          ),
      ],
    );
  }

  @override
  Future<ReturnIntakeHistory> intakes(String orderId, {String? after}) async {
    final cases = (await this.cases()).items;
    return ReturnIntakeHistory(
      orderId: orderId,
      observedAt: DateTime.now(),
      items: [
        for (final value in cases)
          if (value.orderId == orderId)
            ReturnIntakeRecord(
              state: ReturnIntakeState.committed,
              createdAt: value.createdAt,
              caseId: value.id,
            ),
      ],
    );
  }

  static Future<CustomerOrder> _mvpOrder(
    LocalMvpOrdersRepository orders,
    String id,
  ) async {
    final order = await orders.order(id);
    final items = order.snapshot?.items ?? const [];
    return CustomerOrder(
      id: order.id,
      status: const {'DELIVERED', 'COMPLETED'}.contains(order.status)
          ? OrderStatus.delivered
          : OrderStatus.confirmed,
      totalItems: items.fold(0, (sum, item) => sum + item.quantity),
      total: order.total,
      createdAt: order.createdAt,
      address: order.snapshot?.address.street ?? '',
      items: [
        for (final item in items)
          OrderItem(
            name: item.name ?? item.sku,
            variantName: item.sku,
            quantity: item.quantity,
            price: item.unitPrice ?? Money.vnd(0),
          ),
      ],
    );
  }

  @override
  Future<String> create(
    ReturnDraft draft, {
    required String idempotencyKey,
  }) async {
    final owner = _owner(), key = '$owner:$idempotencyKey';
    final existing = _requests[key];
    if (existing != null) return existing;
    final ctx = await context(draft.orderId);
    final lines = {for (final line in ctx.lines) line.id: line};
    if (draft.quantities.isEmpty ||
        draft.quantities.entries.any(
          (e) =>
              !lines.containsKey(e.key) ||
              e.value < 1 ||
              e.value > lines[e.key]!.maximum,
        )) {
      throw const ApiException(
        Failure(
          kind: FailureKind.conflict,
          message: 'Sản phẩm hoặc số lượng đã thay đổi. Vui lòng kiểm tra lại.',
        ),
      );
    }
    final id = 'LOCAL-RET-${const Uuid().v4()}';
    final exchange = draft.resolution == ReturnResolution.exchange;
    _cases[id] = ReturnCase(
      id: id,
      number: 'RT-${id.substring(10, 18).toUpperCase()}',
      orderId: draft.orderId,
      status: 'REQUESTED',
      reason: draft.details,
      exchange: exchange ? 'Đổi cùng sản phẩm và quy cách' : '',
      refund: ReturnRefund(
        exchange ? 'NOT_REQUIRED' : 'PENDING_APPROVAL',
        Money.vnd(0),
      ),
      lines: [
        for (final entry in draft.quantities.entries)
          ReturnCaseLine(lines[entry.key]!.name, entry.value),
      ],
      createdAt: DateTime.now(),
    );
    _owners[id] = owner;
    _requests[key] = id;
    for (final entry in draft.quantities.entries) {
      _claimed[entry.key] = (_claimed[entry.key] ?? 0) + entry.value;
    }
    // Bank details/evidence URLs are not retained in the mock case projection.
    return id;
  }

  @override
  Future<String> resume(String orderId) async => throw const ApiException(
    Failure(
      kind: FailureKind.notFound,
      message: 'Không còn yêu cầu nào chờ gửi lại.',
    ),
  );

  @override
  Future<ReturnCasePageData> cases({int page = 1}) async {
    final owner = _owner();
    return ReturnCasePageData(
      items: [
        for (final value in _cases.values)
          if (_owners[value.id] == owner) value,
      ]..sort((a, b) => b.createdAt.compareTo(a.createdAt)),
    );
  }

  @override
  Future<void> supplement(
    ReturnCase value,
    String message, {
    required String idempotencyKey,
  }) async {
    final current = await detail(value.id);
    if (!current.needsInformation || current.revision != value.revision) {
      throw const ApiException(
        Failure(
          kind: FailureKind.conflict,
          message: 'Hồ sơ không còn chờ bổ sung. Hãy tải lại.',
        ),
      );
    }
    _cases[value.id] = ReturnCase(
      id: current.id,
      number: current.number,
      orderId: current.orderId,
      status: 'REVIEWING',
      reason: current.reason,
      revision: current.revision + 1,
      refund: current.refund,
      lines: current.lines,
      supplements: [
        ...current.supplements,
        ReturnSupplement(message, DateTime.now()),
      ],
      createdAt: current.createdAt,
    );
  }

  @override
  Future<ReturnCase> detail(String id) async {
    final owner = _owner();
    if (_owners[id] != owner || !_cases.containsKey(id)) {
      throw const ApiException(
        Failure(
          kind: FailureKind.forbidden,
          message: 'Hồ sơ không tồn tại hoặc bạn không có quyền xem.',
        ),
      );
    }
    return _cases[id]!;
  }
}
