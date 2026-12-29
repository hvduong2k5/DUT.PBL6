import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';

/// The AI service also answers visitors. When it refuses a customer's session,
/// chat and suggestions continue without the account instead of failing.
class GuestFallback {
  GuestFallback(this._customerId);
  final String? Function() _customerId;

  /// The refused customer, so the service is not asked again until a restart.
  String? _refused;

  Future<T> run<T>(Future<T> Function(bool anonymous) request) async {
    final customer = _customerId();
    if (customer == null) return request(false);
    if (_refused == customer) return request(true);
    try {
      return await request(false);
    } on ApiException catch (error) {
      if (error.failure.kind != FailureKind.unauthenticated &&
          error.failure.kind != FailureKind.forbidden) {
        rethrow;
      }
      final reply = await request(true);
      _refused = customer;
      return reply;
    }
  }
}
