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

/// Request option: go out as a visitor, without the customer's credential.
const _anonymous = 'anonymous';

/// Request option: a credential for this request only, such as a payment grant.
const _bearer = 'bearer';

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
          if (options.extra[_bearer] case final String bearer) {
            options.headers['Authorization'] = 'Bearer $bearer';
            handler.next(options);
            return;
          }
          if (options.extra[_anonymous] == true) {
            options.headers.remove('Authorization');
            handler.next(options);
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
        error.requestOptions.extra[_anonymous] == true ||
        error.requestOptions.extra[_bearer] != null ||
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

  /// A write is not replayed unless its caller calls it repeatable: the
  /// customer decides whether to repeat it.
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

  /// Repeated once with the fresh session: for reads, which change nothing,
  /// and for writes that the service refuses before it acts on them.
  Future<Object?> _repeatable(
    Future<Response<Object?>> Function() request,
  ) async {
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
    bool anonymous = false,
    String? bearer,
  }) async => _asMap(
    await _repeatable(
      () => dio.get<Object?>(
        path,
        queryParameters: query,
        options: Options(
          headers: headers,
          extra: {_anonymous: anonymous, _bearer: ?bearer},
        ),
      ),
    ),
  );

  Future<List<Map<String, dynamic>>> getJsonList(String path) async {
    final data = await _repeatable(() => dio.get<Object?>(path));
    if (data is! List || data.any((item) => item is! Map)) {
      throw const FormatException('Expected a JSON object array');
    }
    return data.map((item) => Map<String, dynamic>.from(item as Map)).toList();
  }

  Future<Map<String, dynamic>> postJson(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
    bool repeatable = false,
    bool anonymous = false,
  }) async {
    Future<Response<Object?>> request() => dio.post<Object?>(
      path,
      data: data,
      options: Options(headers: headers, extra: {_anonymous: anonymous}),
    );
    if (repeatable) return _asMap(await _repeatable(request));
    try {
      return _asMap((await request()).data);
    } on DioException catch (error) {
      throw await _failure(error);
    }
  }

  /// Opens a streamed reply such as server-sent events. A refused session is
  /// reported before the stream starts, so the request is repeatable.
  Future<Stream<List<int>>> postStream(
    String path, {
    Object? data,
    Map<String, dynamic>? headers,
    Duration? receiveTimeout,
    bool anonymous = false,
  }) async {
    final body = await _repeatable(
      () => dio.post<Object?>(
        path,
        data: data,
        options: Options(
          headers: headers,
          responseType: ResponseType.stream,
          receiveTimeout: receiveTimeout,
          extra: {_anonymous: anonymous},
        ),
      ),
    );
    return (body! as ResponseBody).stream.cast<List<int>>();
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
