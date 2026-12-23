import 'package:dio/dio.dart';
import 'package:mobile_app/core/config/api_config.dart';
import 'package:mobile_app/core/network/api_error_mapper.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/storage/token_store.dart';
import 'package:mobile_app/core/network/session_cookies.dart';
import 'package:mobile_app/core/error/failures.dart';

// Order serves the pinned integer-VND customer representation by negotiation.
const mvpCustomerHeaders = <String, String>{
  'Accept': 'application/vnd.omama.customer-mvp+json, application/json',
};

const _publicTracePath = '/api/v2/trace/';

class ApiClient {
  ApiClient({
    Dio? dio,
    TokenStore? tokenStore,
    String? baseUrl,
    Future<String?> Function()? accessTokenReader,
    bool manageCookies = true,
  }) : _tokenStore = tokenStore ?? TokenStore(),
       dio =
           dio ??
           Dio(
             BaseOptions(
               baseUrl: baseUrl ?? ApiConfig.baseUrl,
               connectTimeout: ApiConfig.connectTimeout,
               receiveTimeout: ApiConfig.receiveTimeout,
               headers: const {'Accept': 'application/json'},
             ),
           ) {
    _cookies = manageCookies ? SessionCookies(this.dio) : null;
    if (!manageCookies) {
      this.dio.options.followRedirects = false;
    }
    final authorizedBase = Uri.parse(baseUrl ?? this.dio.options.baseUrl);
    this.dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) async {
          final sameOrigin = options.uri.origin == authorizedBase.origin;
          if (accessTokenReader != null &&
              sameOrigin &&
              options.uri.path.startsWith(_publicTracePath)) {
            // Public route outside v1: never attach the customer credential.
            options.headers.remove('Authorization');
            handler.next(options);
            return;
          }
          if (accessTokenReader != null &&
              (!sameOrigin || !options.uri.path.startsWith('/api/v1/'))) {
            handler.reject(
              DioException(
                requestOptions: options,
                type: DioExceptionType.cancel,
                error: 'Credential destination denied',
              ),
            );
            return;
          }
          try {
            final token =
                await (accessTokenReader?.call() ??
                    _tokenStore.readAccessToken());
            if (token != null && token.isNotEmpty) {
              options.headers['Authorization'] = 'Bearer $token';
            } else if (accessTokenReader != null) {
              options.headers.remove('Authorization');
            }
            handler.next(options);
          } catch (_) {
            handler.reject(
              DioException(
                requestOptions: options,
                error: 'Session storage unavailable',
                type: DioExceptionType.unknown,
              ),
            );
          }
        },
      ),
    );
  }
  final Dio dio;
  final TokenStore _tokenStore;
  late final SessionCookies? _cookies;
  Future<bool> Function()? recoverSession;
  Future<bool>? _recovery;
  Future<void> clearSessionCookies() async => _cookies?.clear();

  Future<bool> _recovered(DioException error) async {
    if (error.response?.statusCode != 401 ||
        error.requestOptions.path.startsWith('/api/v1/auth/') ||
        recoverSession == null) {
      return false;
    }
    try {
      return await (_recovery ??= recoverSession!().whenComplete(
        () => _recovery = null,
      ));
    } catch (_) {
      // The original failure remains actionable.
      return false;
    }
  }

  /// A write is never replayed: the customer decides whether to repeat it.
  Future<ApiException> _failure(DioException error) async {
    final failure = ApiErrorMapper.fromDio(error);
    if (!await _recovered(error)) return ApiException(failure);
    return ApiException(
      Failure(
        kind: failure.kind,
        message: 'Phiên vừa được làm mới. Vui lòng thử lại thao tác.',
        code: failure.code,
        requestId: failure.requestId,
        operationId: failure.operationId,
      ),
    );
  }

  /// A read changes nothing, so it is repeated once with the fresh session.
  Future<Object?> _read(Future<Response<Object?>> Function() request) async {
    try {
      return (await request()).data;
    } on DioException catch (error) {
      if (!await _recovered(error)) {
        throw ApiException(ApiErrorMapper.fromDio(error));
      }
    }
    try {
      return (await request()).data;
    } on DioException catch (error) {
      throw ApiException(ApiErrorMapper.fromDio(error));
    }
  }

  Future<Map<String, dynamic>> getJson(
    String path, {
    Map<String, dynamic>? query,
    Map<String, dynamic>? headers,
  }) async => _asMap(
    await _read(
      () => dio.get<Object?>(
        path,
        queryParameters: query,
        options: Options(headers: headers),
      ),
    ),
  );

  Future<List<Map<String, dynamic>>> getJsonList(String path) async {
    final data = await _read(() => dio.get<Object?>(path));
    if (data is! List || data.any((item) => item is! Map)) {
      throw const FormatException('Expected a JSON object array');
    }
    return data.map((item) => Map<String, dynamic>.from(item as Map)).toList();
  }

  Future<Map<String, dynamic>> postJson(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
  }) async {
    try {
      final response = await dio.post<Object?>(
        path,
        data: data,
        options: Options(headers: headers),
      );
      return _asMap(response.data);
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  /// Opens a streamed reply such as server-sent events.
  Future<Stream<List<int>>> postStream(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
    Duration? receiveTimeout,
  }) async {
    try {
      final response = await dio.post<Object?>(
        path,
        data: data,
        options: Options(
          headers: headers,
          responseType: ResponseType.stream,
          receiveTimeout: receiveTimeout,
        ),
      );
      return (response.data! as ResponseBody).stream.cast<List<int>>();
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  Future<void> putVoid(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
  }) async {
    try {
      await dio.put<Object?>(
        path,
        data: data,
        options: Options(headers: headers),
      );
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  Future<void> deleteVoid(String path, {Map<String, dynamic>? headers}) async {
    try {
      await dio.delete<Object?>(path, options: Options(headers: headers));
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  Future<Map<String, dynamic>> putJson(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
  }) async {
    try {
      final response = await dio.put<Object?>(
        path,
        data: data,
        options: Options(headers: headers),
      );
      return _asMap(response.data);
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  Future<Map<String, dynamic>> deleteJson(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
  }) async {
    try {
      final response = await dio.delete<Object?>(
        path,
        data: data,
        options: Options(headers: headers),
      );
      return _asMap(response.data);
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  static Map<String, dynamic> _asMap(Object? value) =>
      value is Map ? Map<String, dynamic>.from(value) : <String, dynamic>{};
}
