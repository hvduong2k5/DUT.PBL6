import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/data/mock_auth_repository.dart';
import 'package:mobile_app/features/auth/domain/auth_repository.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'identity_auth_repository_test.dart' show Fixture, session;
import 'identity_ui_test.dart' show field, identityDependencies, phoneViewport;

const _old = 'OldSynthetic!2026';
const _new = 'NewSynthetic!2026';
const _path = '/settings/password';

/// Answers the password route with [replies] in turn, then with success.
List<RequestOptions> passwordReplies(
  Fixture f,
  List<(int, Map<String, dynamic>)> replies,
) {
  final calls = <RequestOptions>[];
  f.dio.interceptors.insert(
    0,
    InterceptorsWrapper(
      onRequest: (request, handler) {
        if (!request.uri.path.endsWith('/users/me/password')) {
          return handler.next(request);
        }
        calls.add(request);
        if (calls.length > replies.length) {
          return handler.resolve(
            Response(
              requestOptions: request,
              statusCode: 200,
              data: {'success': true, 'data': null},
            ),
          );
        }
        final (status, body) = replies[calls.length - 1];
        handler.reject(
          DioException(
            requestOptions: request,
            type: DioExceptionType.badResponse,
            response: Response(
              requestOptions: request,
              statusCode: status,
              data: body,
            ),
          ),
        );
      },
    ),
  );
  return calls;
}

void main() {
  group('Identity session', () {
    test('an expired access token is refreshed and the change sent once more, '
        'and the app sees a success', () async {
      final f = Fixture();
      final cubit = AuthCubit(f.repo);
      addTearDown(cubit.close);
      await cubit.signInWithBrowser();
      final calls = passwordReplies(f, [(401, {})]);
      await cubit.changePassword(_old, _new);
      expect(calls.map((r) => r.headers['Authorization']), [
        'Bearer access.fixture',
        'Bearer rotated.access',
      ]);
      expect(calls.last.data, {'currentPassword': _old, 'newPassword': _new});
      expect(cubit.state.user, isNotNull);
    });

    test(
      'a session that cannot be refreshed signs out without a second try',
      () async {
        final f = Fixture();
        final cubit = AuthCubit(f.repo);
        addTearDown(cubit.close);
        await cubit.signInWithBrowser();
        f.statuses['/api/v1/public/auth/tokens/refresh'] = 401;
        final calls = passwordReplies(f, [(401, {}), (401, {})]);
        await expectLater(
          cubit.changePassword(_old, _new),
          throwsA(
            isA<ApiException>().having(
              (e) => e.failure.kind,
              'kind',
              FailureKind.unauthenticated,
            ),
          ),
        );
        expect(calls, hasLength(1));
        expect(cubit.state.user, isNull);
      },
    );

    test('a refused change is not repeated', () async {
      final f = Fixture();
      await f.repo.signIn();
      final calls = passwordReplies(f, [(400, {}), (400, {})]);
      await expectLater(
        f.repo.changePassword(currentPassword: _old, newPassword: _new),
        throwsA(isA<ApiException>()),
      );
      expect(calls, hasLength(1));
    });
  });

  group('screen', () {
    Future<void> open(WidgetTester tester, AuthRepository auth) async {
      phoneViewport(tester);
      await tester.pumpWidget(
        OmaApp(
          initialLocation: _path,
          dependencies: identityDependencies(auth),
        ),
      );
      await tester.pumpAndSettle();
    }

    Future<Fixture> signedIn(WidgetTester tester, {String? type}) async {
      final f = Fixture();
      if (type != null) f.principalType = type;
      await f.store.write(session);
      await open(tester, f.repo);
      return f;
    }

    Future<void> submit(
      WidgetTester tester, {
      String current = _old,
      String next = _new,
      String confirm = _new,
    }) async {
      for (final (label, value) in [
        ('Mật khẩu hiện tại', current),
        ('Mật khẩu mới', next),
        ('Xác nhận mật khẩu mới', confirm),
      ]) {
        await tester.ensureVisible(field(label));
        await tester.enterText(field(label), value);
      }
      tester.testTextInput.hide();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Cập nhật mật khẩu'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Cập nhật mật khẩu'));
      await tester.pumpAndSettle();
    }

    String? errorOf(WidgetTester tester, String label) =>
        tester.widget<TextField>(field(label)).decoration?.errorText;

    test('sign-in may return to it', () {
      expect(safeAuthReturnLocation(_path), _path);
    });

    testWidgets('a signed-out visitor signs in and comes back', (tester) async {
      final f = Fixture();
      await open(tester, f.repo);
      expect(field('Mật khẩu hiện tại'), findsNothing);
      await tester.tap(find.text('Đăng nhập').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tiếp tục đăng nhập'));
      await tester.pumpAndSettle();
      expect(field('Mật khẩu hiện tại'), findsOneWidget);
    });

    testWidgets('an employee account can change its password too', (
      tester,
    ) async {
      await signedIn(tester, type: 'EMPLOYEE');
      expect(field('Mật khẩu hiện tại'), findsOneWidget);
    });

    testWidgets('each wrong entry is named beside its field, nothing is sent', (
      tester,
    ) async {
      final f = await signedIn(tester);
      final calls = passwordReplies(f, []);
      await submit(tester, current: '', next: 'short', confirm: 'other');
      expect(
        errorOf(tester, 'Mật khẩu hiện tại'),
        'Vui lòng nhập mật khẩu hiện tại.',
      );
      expect(
        errorOf(tester, 'Mật khẩu mới'),
        'Mật khẩu mới chưa đáp ứng đầy đủ điều kiện.',
      );
      expect(
        errorOf(tester, 'Xác nhận mật khẩu mới'),
        'Mật khẩu xác nhận chưa trùng khớp.',
      );
      await submit(tester, confirm: 'other');
      expect(errorOf(tester, 'Mật khẩu hiện tại'), isNull);
      expect(errorOf(tester, 'Mật khẩu mới'), isNull);
      expect(errorOf(tester, 'Xác nhận mật khẩu mới'), isNotNull);
      expect(calls, isEmpty);
    });

    testWidgets('service errors are shown, then a success ends the form', (
      tester,
    ) async {
      final f = await signedIn(tester);
      final calls = passwordReplies(f, [
        (400, {'message': 'Mật khẩu hiện tại không chính xác.'}),
        (
          422,
          {
            'message': 'Dữ liệu yêu cầu không hợp lệ',
            'errors': [
              {'field': 'newPassword', 'message': 'Mật khẩu mới chưa hợp lệ'},
            ],
          },
        ),
      ]);
      await submit(tester);
      expect(find.text('Mật khẩu hiện tại không chính xác.'), findsOneWidget);
      await submit(tester);
      expect(errorOf(tester, 'Mật khẩu mới'), 'Mật khẩu mới chưa hợp lệ');
      await submit(tester);
      expect(calls, hasLength(3));
      expect(
        find.text('Mật khẩu đã được cập nhật thành công.'),
        findsOneWidget,
      );
      expect(find.byType(TextField), findsNothing);
      await tester.tap(find.text('Về tài khoản'));
      await tester.pumpAndSettle();
      expect(find.text('Hồ sơ cá nhân'), findsOneWidget);
    });

    testWidgets('a problem is told beside the button on a short screen', (
      tester,
    ) async {
      final f = await signedIn(tester);
      passwordReplies(f, [
        (400, {'message': 'Mật khẩu hiện tại không chính xác.'}),
      ]);
      // The top of the form is out of sight when the button is in view.
      tester.view.physicalSize = const Size(393, 400);
      await tester.pumpAndSettle();
      await submit(tester);
      expect(
        find.text('Mật khẩu hiện tại không chính xác.').hitTestable(),
        findsOneWidget,
      );
      await tester.drag(find.byType(ListView), const Offset(0, 2000));
      await tester.pumpAndSettle();
      await submit(tester, current: '');
      expect(
        find.text('Vui lòng kiểm tra lại các ô được đánh dấu.').hitTestable(),
        findsOneWidget,
      );
    });

    testWidgets('large text fits on a small phone', (tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await signedIn(tester);
      await submit(tester, current: '', next: 'short', confirm: 'other');
      expect(tester.takeException(), isNull);
    });

    testWidgets('an account kept elsewhere is told so', (tester) async {
      final auth = MockAuthRepository();
      await tester.runAsync(
        () => auth.login(phoneNumber: '0905123456', password: 'Password@123'),
      );
      await open(tester, auth);
      expect(find.byType(TextField), findsNothing);
      expect(find.text('Chưa thể đổi mật khẩu'), findsOneWidget);
    });
  });
}
