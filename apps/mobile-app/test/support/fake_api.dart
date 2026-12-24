import 'package:dio/dio.dart';
import 'package:mobile_app/core/network/api_client.dart';

class FakeReply {
  const FakeReply(this.body, [this.status = 200]);
  final Object? body;
  final int status;
}

/// Records requests and answers from [reply]; no socket is ever opened.
class FakeApi {
  FakeApi(this.reply) {
    dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) {
          requests.add(options);
          final answer = reply(options);
          final response = Response<Object?>(
            requestOptions: options,
            statusCode: answer.status,
            data: answer.body,
          );
          if (answer.status < 400) {
            handler.resolve(response);
          } else {
            handler.reject(
              DioException(
                requestOptions: options,
                response: response,
                type: DioExceptionType.badResponse,
              ),
            );
          }
        },
      ),
    );
  }
  final FakeReply Function(RequestOptions options) reply;
  final Dio dio = Dio(BaseOptions(baseUrl: 'http://localhost'));
  final List<RequestOptions> requests = [];
  late final ApiClient client = ApiClient(dio: dio);
}
