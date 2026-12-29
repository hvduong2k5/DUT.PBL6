import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import 'package:mobile_app/features/orders/domain/mvp_order_models.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';

class RestMvpOrdersRepository implements MvpOrdersRepository {
  const RestMvpOrdersRepository(
    this._client, {
    this._paymentBearer,
    this._withheldActions = const {},
  });
  final ApiClient _client;

  /// Reads payments with this grant instead of the client's own credential.
  final String? _paymentBearer;

  /// Actions the service lists but refuses to the current reader.
  final Set<String> _withheldActions;
  String _path(String id) => '/api/v1/orders/${checkoutId(id)}';
  @override
  Future<MvpOrderPageData> firstPage() async => MvpOrderPageData.fromJson(
    await _client.getJson('/api/v1/orders', headers: mvpCustomerHeaders),
  );
  @override
  Future<MvpOrder> order(String id) async {
    final json = await _client.getJson(_path(id), headers: mvpCustomerHeaders);
    final value = MvpOrder.fromJson({
      ...json,
      'allowed_actions': [
        for (final action in json['allowed_actions'] as List)
          if (!_withheldActions.contains(action)) action,
      ],
    });
    if (value.id != id) throw const FormatException('Order identity mismatch');
    return value;
  }

  @override
  Future<MvpPaymentStatus> payment(String id) async {
    final value = MvpPaymentStatus.fromJson(
      await _client.getJson(
        '${_path(id)}/payment',
        headers: mvpCustomerHeaders,
        bearer: _paymentBearer,
      ),
    );
    if (value.orderId != id) {
      throw const FormatException('Payment identity mismatch');
    }
    return value;
  }

  @override
  Future<MvpPaymentInstructions> instructions(String id) async {
    final value = MvpPaymentInstructions.fromJson(
      await _client.getJson(
        '${_path(id)}/payment-instructions',
        headers: mvpCustomerHeaders,
        bearer: _paymentBearer,
      ),
    );
    if (value.orderId != id) {
      throw const FormatException('Payment instructions identity mismatch');
    }
    return value;
  }

  @override
  Future<MvpCancellation> cancel(MvpCancellationCommand command) async {
    final value = MvpCancellation.fromJson(
      await _client.postJson(
        '${_path(command.orderId)}/cancel',
        data: command.body,
        headers: {
          ...mvpCustomerHeaders,
          'Idempotency-Key': command.key,
          'If-Match': command.version.toString(),
        },
      ),
    );
    if (value.orderId != command.orderId || value.version < command.version) {
      throw const FormatException('Cancellation context mismatch');
    }
    return value;
  }
}
