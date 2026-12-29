import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';

void main() {
  const base = 'https://api.example.test';
  late List<RequestOptions> sent;

  ApiClient client() {
    sent = [];
    final result = ApiClient(
      dio: Dio(BaseOptions(baseUrl: base)),
      baseUrl: base,
      accessTokenReader: () async => 'synthetic-fixture',
      manageCookies: false,
    );
    result.dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) {
          sent.add(options);
          handler.resolve(
            Response(requestOptions: options, statusCode: 200, data: {'ok': 1}),
          );
        },
      ),
    );
    return result;
  }

  test('identity mode sends the credential to the v1 API', () async {
    await client().getJson('/api/v1/orders');
    expect(sent.single.headers['Authorization'], 'Bearer synthetic-fixture');
  });

  test('identity mode reads public trace without the credential', () async {
    await client().getJson('/api/v2/trace/AAAAAAAAAAAAAAAAAAAAAAAA');
    expect(sent.single.headers.containsKey('Authorization'), isFalse);
  });

  for (final path in [
    '/api/v2/orders',
    '/api/v2/trace/../orders',
    '/api/v2/tracex/AAAA',
    '/internal/health',
    'https://other.example.test/api/v2/trace/AAAAAAAAAAAAAAAAAAAAAAAA',
    'https://other.example.test/api/v1/orders',
  ]) {
    test('identity mode refuses $path', () async {
      await expectLater(client().getJson(path), throwsA(isA<ApiException>()));
      expect(sent, isEmpty);
    });
  }
}
