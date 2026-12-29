import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';

/// The sample answer arrives on timers, which pumpAndSettle does not wait for.
Future<void> _answered(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 3));
  await tester.pumpAndSettle();
}

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  tearDown(() => AppFeatures.current = const AppFeatures.all());

  for (final scale in [1.0, 1.6]) {
    testWidgets('a starter question leads to a product at scale $scale', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(360, 800);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await tester.pumpWidget(
        OmaApp(
          initialLocation: '/assistant',
          dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        find.textContaining('Chào bạn! Bạn muốn tìm món gì'),
        findsOneWidget,
      );
      final chip = find.text('Quà biếu dưới 500.000 đ');
      final page = find
          .descendant(
            of: find.byType(ListView),
            matching: find.byType(Scrollable),
          )
          .first;
      await tester.scrollUntilVisible(chip, 200, scrollable: page);
      await tester.pumpAndSettle();
      await tester.tap(chip);
      await _answered(tester);
      // The newest answer is anchored to the bottom; the question is above it.
      await tester.scrollUntilVisible(
        find.text('Tìm quà biếu dưới 500.000 đ'),
        200,
        scrollable: page,
      );
      final detail = find.text('Xem chi tiết').first;
      await tester.ensureVisible(detail);
      await tester.pumpAndSettle();
      await tester.tap(detail);
      await tester.pumpAndSettle();
      expect(find.text('Chi tiết sản phẩm'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('a suggested product can go straight to the cart', (
    tester,
  ) async {
    final dependencies = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.pumpWidget(
      OmaApp(initialLocation: '/assistant', dependencies: dependencies),
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'mè xửng');
    await tester.pump();
    await tester.tap(find.byTooltip('Gửi tin nhắn'));
    await _answered(tester);
    final add = find.text('Thêm vào giỏ').first;
    await tester.ensureVisible(add);
    await tester.pumpAndSettle();
    await tester.tap(add);
    await tester.pumpAndSettle();
    expect(find.text('Đã thêm vào giỏ hàng'), findsOneWidget);
    final cart = await tester.runAsync(dependencies.cartRepository.getCart);
    expect(cart!.totalItems, 1);
  });

  testWidgets('home opens the assistant and its privacy page', (tester) async {
    await tester.pumpWidget(
      OmaApp(
        initialLocation: '/',
        dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Tư vấn'));
    await tester.pumpAndSettle();
    expect(find.text('Trợ lý Gói Huế'), findsOneWidget);
    await tester.tap(find.byTooltip('Mở menu trợ lý'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Quyền riêng tư & lưu lịch sử'));
    await tester.pumpAndSettle();
    expect(find.text('Quyền riêng tư của bạn'), findsOneWidget);
    expect(find.text('Đăng nhập'), findsOneWidget);
  });

  testWidgets('a customer controls saved history', (tester) async {
    final dependencies = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.runAsync(
      () => dependencies.authRepository.login(
        phoneNumber: '0905123456',
        password: 'local-fixture',
      ),
    );
    await tester.pumpWidget(
      OmaApp(initialLocation: '/assistant', dependencies: dependencies),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Mở menu trợ lý'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Quyền riêng tư & lưu lịch sử'));
    await tester.pumpAndSettle();
    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();
    expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
  });

  testWidgets('a switched-off assistant has no entry', (tester) async {
    AppFeatures.current = const AppFeatures.only({});
    expect(AppFeatures.forPath('/assistant'), AppFeature.aiChat);
    await tester.pumpWidget(
      OmaApp(
        initialLocation: '/',
        dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Tư vấn'), findsNothing);
  });
}
