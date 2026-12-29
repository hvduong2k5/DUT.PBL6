import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/features/trace/domain/trace_repository.dart';

/// Public Kong route `GET /api/v2/trace/{qr_code}` (traceability-public-v2).
class RestTraceRepository implements TraceRepository {
  const RestTraceRepository(this._client);
  final ApiClient _client;
  static final _code = RegExp(r'^[A-Za-z0-9_-]{22,160}$');

  @override
  Future<TraceRecord> lookup(String code) async {
    if (!_code.hasMatch(code)) {
      throw const ApiException(
        Failure(
          kind: FailureKind.validation,
          message:
              'Mã truy xuất gồm 22–160 ký tự chữ, số, gạch nối hoặc gạch dưới.',
        ),
      );
    }
    try {
      return TraceRecord.fromJson(await _client.getJson('/api/v2/trace/$code'));
    } on ApiException catch (error) {
      final message = switch (error.failure.kind) {
        FailureKind.notFound =>
          'Không tìm thấy mã truy xuất. Hãy kiểm tra mã trên bao bì.',
        FailureKind.expired =>
          'Hồ sơ nguồn gốc của lô này đã ngừng công bố. Vui lòng liên hệ hỗ trợ.',
        _ => null,
      };
      if (message == null) rethrow;
      throw ApiException(Failure(kind: error.failure.kind, message: message));
    }
  }
}

class MockTraceRepository implements TraceRepository {
  @override
  Future<TraceRecord> lookup(String code) async {
    if (code != 'QR-OMA-20261015-LOT08') {
      throw const ApiException(
        Failure(
          kind: FailureKind.notFound,
          message: 'Không tìm thấy mã truy xuất. Hãy kiểm tra mã trên bao bì.',
        ),
      );
    }
    return const TraceRecord(
      code: 'QR-OMA-20261015-LOT08',
      product: 'Kẹo Mè Xửng Giòn O Mạ Huế',
      batch: 'LOT-20261015-G08',
      stars: 4,
      certificate: 'OCOP-TTH-2024-089',
      productionDate: '2026-10-15',
      expiryDate: '2027-04-15',
      workshop: 'Xưởng Mè Xửng O Mạ, Hương Thủy, Huế',
      artisan: 'Nghệ nhân Lê Thị O Mạ',
      safety:
          'Dữ liệu chứng nhận mẫu từ API contract; chưa kiểm chứng chứng nhận thực tế.',
      origin: 'Mè vàng Quảng Điền, Đậu phụng A Lưới, Gừng tươi Bạch Mã',
      video: '',
      producer: 'Hợp tác xã Mè Xửng O Mạ',
      process:
          'Rang mè, nấu mạch nha với đường, cán mỏng và cắt miếng thủ công.',
      verifiedAt: '2026-10-20T08:00:00Z',
    );
  }
}
