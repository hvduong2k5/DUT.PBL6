import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/auth/data/local_account_store.dart';
import 'package:mobile_app/features/auth/data/local_auth_repository.dart';

const _phone = '0905123456';
const _next = 'AlphaFixture!2026';

Finder _field(String label) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.labelText == label,
);

void main() {
  late LocalAuthRepository repository;
  setUp(
    () => repository = LocalAuthRepository(store: MemoryLocalAccountStore()),
  );

  Future<void> signIn(String password) =>
      repository.login(phoneNumber: _phone, password: password);

  test(
    'a changed password replaces the old one and keeps the session',
    () async {
      await signIn(LocalAuthRepository.fixturePassword);
      await repository.changePassword(
        currentPassword: LocalAuthRepository.fixturePassword,
        newPassword: _next,
      );
      expect(repository.currentUser?.phoneNumber, _phone);
      await repository.logout();
      await expectLater(
        signIn(LocalAuthRepository.fixturePassword),
        throwsA(isA<ApiException>()),
      );
      await signIn(_next);
      expect(repository.currentUser?.phoneNumber, _phone);
    },
  );

  test(
    'a wrong current password changes nothing and stays signed in',
    () async {
      await signIn(LocalAuthRepository.fixturePassword);
      await expectLater(
        repository.changePassword(currentPassword: 'wrong', newPassword: _next),
        throwsA(
          isA<ApiException>().having(
            (e) => e.failure.message,
            'message',
            'Mật khẩu hiện tại không đúng.',
          ),
        ),
      );
      expect(repository.currentUser?.phoneNumber, _phone);
      await repository.logout();
      await signIn(LocalAuthRepository.fixturePassword);
    },
  );

  test('a signed-out or weak request is refused', () async {
    await expectLater(
      repository.changePassword(
        currentPassword: LocalAuthRepository.fixturePassword,
        newPassword: _next,
      ),
      throwsA(isA<ApiException>()),
    );
    await signIn(LocalAuthRepository.fixturePassword);
    await expectLater(
      repository.changePassword(
        currentPassword: LocalAuthRepository.fixturePassword,
        newPassword: 'short',
      ),
      throwsA(isA<ApiException>()),
    );
  });

  testWidgets('account opens the password form with sample data', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final dependencies = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.runAsync(
      () => dependencies.authRepository.login(
        phoneNumber: _phone,
        password: LocalAuthRepository.fixturePassword,
      ),
    );
    await tester.pumpWidget(
      OmaApp(initialLocation: '/account', dependencies: dependencies),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Đổi mật khẩu'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.text('Đổi mật khẩu'));
    await tester.pumpAndSettle();
    expect(_field('Mật khẩu hiện tại'), findsOneWidget);
    expect(_field('Xác nhận mật khẩu mới'), findsOneWidget);
  });
}
