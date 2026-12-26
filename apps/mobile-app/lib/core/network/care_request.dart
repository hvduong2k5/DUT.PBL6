import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';

const _proxyMessage = 'Unable to process Care request.';
final _uuid = RegExp(
  r'^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$',
  caseSensitive: false,
);

bool isCareId(String value) => _uuid.hasMatch(value);

/// Rejects route-shaped or legacy ids before they reach a Care URL.
String careId(String value, {required String notFound}) {
  if (isCareId(value)) return value;
  throw ApiException(Failure(kind: FailureKind.notFound, message: notFound));
}

/// Identity answers every Care failure with the same English sentence, so the
/// customer text comes from the failure kind; code and request id are kept.
Future<T> careRequest<T>(
  Future<T> Function() request, {
  required String topic,
  required String notFound,
  String? conflict,
}) async {
  try {
    return await request();
  } on ApiException catch (error) {
    final failure = error.failure;
    if (failure.kind == FailureKind.network ||
        failure.kind == FailureKind.timeout ||
        failure.kind == FailureKind.unauthenticated &&
            failure.message != _proxyMessage) {
      rethrow;
    }
    throw ApiException(
      Failure(
        kind: failure.kind,
        message: switch (failure.kind) {
          FailureKind.validation =>
            'Thông tin $topic chưa hợp lệ. Vui lòng kiểm tra lại.',
          FailureKind.unauthenticated =>
            'Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.',
          FailureKind.forbidden =>
            'Tài khoản hiện tại chưa được dùng dịch vụ $topic.',
          FailureKind.notFound => notFound,
          FailureKind.conflict =>
            conflict ?? 'Dữ liệu $topic đã thay đổi. Vui lòng tải lại.',
          FailureKind.rateLimited =>
            'Bạn thao tác quá nhanh. Vui lòng chờ rồi thử lại.',
          _ => 'Dịch vụ $topic đang tạm gián đoạn. Vui lòng thử lại sau.',
        },
        code: failure.code,
        domain: failure.domain,
        fieldErrors: failure.fieldErrors,
        requestId: failure.requestId,
        retryAfterSeconds: failure.retryAfterSeconds,
        operationId: failure.operationId,
      ),
    );
  }
}
