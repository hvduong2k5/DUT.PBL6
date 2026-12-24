import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/features/cart/data/mvp_cart_repository.dart';
import '../account/live_account_activation_test.dart'
    show LiveServer, clientOf, liveDependencies;

LiveServer _active({int stock = 73, int quantity = 2}) =>
    LiveServer(status: 'ACTIVE', phone: '+84905123456')
      ..stock = {'OM-MX-01': stock}
      ..cartQuantity = quantity;

Future<void> _openCart(WidgetTester tester, LiveServer server) async {
  tester.view.physicalSize = const Size(390, 844);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    OmaApp(initialLocation: '/cart', dependencies: liveDependencies(server)),
  );
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  await tester.tap(target);
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

IconButton _increase(WidgetTester tester) => tester.widget<IconButton>(
  find.ancestor(of: find.byIcon(Icons.add), matching: find.byType(IconButton)),
);

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('a line takes stock, photo and product from the catalog', () async {
    final server = _active();
    final repository = MvpCartRepository(clientOf(server));
    final line = (await repository.getCart()).items.single;
    expect(line.variant.stock, 73);
    expect(line.variant.stockKnown, isTrue);
    expect(line.product.id, 'P-1');
    expect(line.product.imageUrl, 'https://img.test/me-xung.webp');

    // The product of a SKU never changes: only its stock is read again.
    server.stock = {'OM-MX-01': 5};
    expect((await repository.getCart()).items.single.variant.stock, 5);
    expect(
      server.requests.where((r) => r.path.endsWith('/products/search')),
      hasLength(1),
    );
  });

  testWidgets('more than 20 can be bought while there is stock', (
    tester,
  ) async {
    final server = _active(quantity: 20);
    await _openCart(tester, server);
    await _tap(tester, find.byIcon(Icons.add));
    expect(server.cartQuantity, 21);
    await _tap(tester, find.byTooltip('Nhập số lượng'));
    await tester.enterText(find.byType(TextField), '73');
    await _tap(tester, find.text('Xong'));
    expect(server.cartQuantity, 73);
    expect(find.text('Còn 73 sản phẩm.'), findsOneWidget);
    expect(_increase(tester).onPressed, isNull);
  });

  testWidgets('a cart above the stock must be reduced first', (tester) async {
    final server = _active(stock: 3, quantity: 4);
    await _openCart(tester, server);
    expect(
      find.text('Chỉ còn 3 sản phẩm, vui lòng giảm số lượng.'),
      findsOneWidget,
    );
    AppPrimaryButton action() =>
        tester.widget<AppPrimaryButton>(find.byType(AppPrimaryButton).last);
    expect(action().onPressed, isNull);
    await _tap(tester, find.byIcon(Icons.remove));
    expect(server.cartQuantity, 3);
    expect(action().onPressed, isNotNull);
  });
}
