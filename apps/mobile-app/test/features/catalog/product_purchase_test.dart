import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/features/catalog/data/rest_catalog_remote_data_source.dart';
import 'package:mobile_app/features/catalog/data/rest_catalog_repository.dart';
import '../account/live_account_activation_test.dart'
    show LiveServer, clientOf, liveDependencies;

LiveServer _active() => LiveServer(status: 'ACTIVE', phone: '+84905123456');

Future<void> _openProduct(WidgetTester tester, LiveServer server) async {
  tester.view.physicalSize = const Size(390, 844);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    OmaApp(
      initialLocation: '/product/P-1',
      dependencies: liveDependencies(
        server,
        catalog: RestCatalogRepository(
          RestCatalogRemoteDataSource(clientOf(server)),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle(const Duration(seconds: 1));
  await tester.ensureVisible(find.byTooltip('Tăng số lượng'));
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

AppPrimaryButton _action(WidgetTester tester) =>
    tester.widget<AppPrimaryButton>(find.byType(AppPrimaryButton).first);

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  testWidgets('starts on the first variant in stock and keeps the quantity', (
    tester,
  ) async {
    final server = _active()..stock = {'SOLD': 0, 'B': 9, 'C': 2};
    await _openProduct(tester, server);
    expect(find.text('SKU: B'), findsOneWidget);
    for (var i = 0; i < 2; i++) {
      await _tap(tester, find.byTooltip('Tăng số lượng'));
    }
    expect(find.text('150.000đ'), findsOneWidget);

    await _tap(tester, find.textContaining('Gói 3'));
    expect(find.text('SKU: C'), findsOneWidget);
    expect(find.text('Còn 2 sản phẩm.'), findsOneWidget);
    await _tap(tester, find.text('Thêm vào giỏ'));
    expect(server.added, {'sku_code': 'C', 'quantity': 2, 'revision': 3});
  });

  testWidgets('stock is the only limit, and a quantity can be typed', (
    tester,
  ) async {
    final server = _active()..stock = {'B': 73};
    await _openProduct(tester, server);
    expect(find.text('Còn 73 sản phẩm.'), findsOneWidget);
    await _tap(tester, find.byTooltip('Nhập số lượng'));
    await tester.enterText(find.byType(TextField), '74');
    await _tap(tester, find.text('Xong'));
    expect(find.text('Nhập số từ 1 đến 73.'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '73');
    await _tap(tester, find.text('Xong'));
    await _tap(tester, find.text('Thêm vào giỏ'));
    expect(server.added!['quantity'], 73);
  });

  testWidgets('counts what the cart already holds towards the limit', (
    tester,
  ) async {
    // The cart of the test server already has two of this SKU.
    await _openProduct(tester, _active()..stock = {'OM-MX-01': 3});
    expect(find.text('Còn 3 sản phẩm, trong giỏ đã có 2.'), findsOneWidget);
  });

  testWidgets('opens the cart when it already holds all that is left', (
    tester,
  ) async {
    await _openProduct(tester, _active()..stock = {'OM-MX-01': 2});
    expect(
      find.text('Trong giỏ đã có 2, đủ số lượng có thể mua.'),
      findsOneWidget,
    );
    await _tap(tester, find.text('Xem giỏ hàng'));
    expect(find.text('Tóm tắt đơn hàng'), findsOneWidget);
    await tester.pumpAndSettle(const Duration(seconds: 1));
  });

  testWidgets('a successful add offers the cart', (tester) async {
    await _openProduct(tester, _active());
    await _tap(tester, find.text('Thêm vào giỏ'));
    expect(find.text('Đã thêm vào giỏ hàng'), findsOneWidget);
    await _tap(tester, find.text('Xem giỏ'));
    expect(find.text('Tóm tắt đơn hàng'), findsOneWidget);
    await tester.pumpAndSettle(const Duration(seconds: 1));
  });

  testWidgets('a pending account is led to the profile, cart stays honest', (
    tester,
  ) async {
    await _openProduct(tester, LiveServer());
    await _tap(tester, find.text('Thêm vào giỏ'));
    expect(find.textContaining('hoàn thiện hồ sơ'), findsOneWidget);
    await _tap(tester, find.text('Đến hồ sơ'));
    expect(find.textContaining('chờ kích hoạt'), findsOneWidget);
    await _tap(tester, find.byTooltip('Quay lại'));
    await _tap(tester, find.byTooltip('Giỏ hàng').first);
    expect(find.text('Hoàn thiện hồ sơ để mua hàng'), findsOneWidget);
    expect(find.text('Giỏ hàng trống'), findsNothing);
  });

  testWidgets('a signed-out visitor is offered to sign in', (tester) async {
    await _openProduct(tester, LiveServer()..signedIn = false);
    await _tap(tester, find.text('Thêm vào giỏ'));
    expect(find.text('Đăng nhập để thêm vào giỏ hàng.'), findsOneWidget);
    expect(find.widgetWithText(SnackBarAction, 'Đăng nhập'), findsOneWidget);
  });

  testWidgets('says why a product cannot be bought', (tester) async {
    await _openProduct(tester, _active()..stock = {'A': 0});
    expect(_action(tester).label, 'Tạm hết hàng');
    expect(_action(tester).onPressed, isNull);
  });

  testWidgets('does not call unknown stock sold out', (tester) async {
    await _openProduct(tester, _active()..stock = {'A': null});
    expect(_action(tester).label, 'Đang cập nhật tồn kho');
    expect(_action(tester).onPressed, isNull);
  });
}
