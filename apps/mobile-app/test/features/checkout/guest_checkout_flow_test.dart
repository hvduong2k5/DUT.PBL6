import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import '../../support/guest_server.dart';
import '../auth/identity_ui_test.dart' show field, phoneViewport;

Future<void> _fill(WidgetTester tester, String sku) =>
    tester.runAsync(() async {
      final d = guestServerDependencies(tester.server);
      final product = await d.catalogRepository.product('P-$sku');
      await d.cartRepository.add(product, product.variants.first, 2);
    });

extension on WidgetTester {
  static final _servers = Expando<GuestServer>();
  GuestServer get server => _servers[this] ??= GuestServer();

  Future<void> open(
    String location, {
    bool signedIn = false,
    AppDependencies? dependencies,
  }) async {
    phoneViewport(this);
    await pumpWidget(
      OmaApp(
        key: UniqueKey(),
        initialLocation: location,
        dependencies:
            dependencies ?? guestServerDependencies(server, signedIn: signedIn),
      ),
    );
    await pumpAndSettle();
  }

  Future<void> tapText(String text) async {
    await scrollUntilVisible(
      find.text(text),
      150,
      scrollable: find.byType(Scrollable).first,
    );
    await ensureVisible(find.text(text));
    await pumpAndSettle();
    await tap(find.text(text));
    await pumpAndSettle();
  }

  Future<void> choose(String label, String value) async {
    await tap(find.text(label), warnIfMissed: false);
    await pumpAndSettle();
    await tap(find.text(value).last);
    await pumpAndSettle();
  }

  Future<void> typeAddress() async {
    await enterText(field('Họ và tên *'), 'Khách Vãng Lai');
    await enterText(field('Số điện thoại *'), '0905000002');
    await choose('Tỉnh/Thành phố *', 'Thành phố Đà Nẵng');
    await choose('Phường/Xã *', 'Phường Sơn Trà');
    await enterText(field('Địa chỉ chi tiết *'), '2 Võ Nguyên Giáp');
    await tapText('Dùng địa chỉ này');
  }

  /// From the filled cart to the created order.
  Future<void> placeOrder() async {
    await tap(find.text('Xem báo giá'));
    await pumpAndSettle();
    await tap(find.text('Nhập địa chỉ nhận hàng'));
    await pumpAndSettle();
    await typeAddress();
    await tapText('Lấy báo giá cả giỏ');
    await tapText('Xác nhận đặt hàng');
    await tap(find.text('Kiểm tra lại yêu cầu'));
    await pumpAndSettle();
    expect(find.text('Đã tạo đơn hàng'), findsOneWidget);
  }
}

void main() {
  setUp(() {
    // Backend mode as shipped: no optional feature is switched on.
    AppFeatures.current = AppFeatures.resolve(
      DataSourceMode.backend,
      defines: const {},
    );
    addTearDown(() => AppFeatures.current = const AppFeatures.all());
  });

  testWidgets('a visitor quotes, orders, pays and finds the order again', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    await tester.open('/cart');
    await tester.placeOrder();
    expect(find.textContaining('Đăng nhập'), findsNothing);

    await tester.tapText('Xem đơn hàng');
    expect(find.text('GH-1'), findsOneWidget);
    expect(find.textContaining('Lưu lại mã đơn'), findsOneWidget);
    expect(find.text('Yêu cầu hủy đơn'), findsNothing);
    await tester.tapText('Xem thanh toán');
    expect(find.text('Chờ thanh toán'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('OMPABCDEFGHIJKL'),
      150,
      scrollable: find.byType(Scrollable).first,
    );

    // The app was closed since; only the device remembers the order.
    await tester.open('/track-order');
    expect(find.text('GH-1'), findsOneWidget);
    expect(find.textContaining('65.000'), findsOneWidget);
    // The service has no order-code lookup yet, so none is offered.
    expect(find.text('Gửi mã xác minh'), findsNothing);
    await tester.tap(find.text('GH-1'));
    await tester.pumpAndSettle();
    expect(find.text('Chi tiết đơn hàng'), findsOneWidget);
    await tester.tapText('Đơn đã đặt trên máy này');
    expect(find.text('Tra cứu đơn khách'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('the typed address can be corrected before the quote', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    await tester.open('/cart');
    await tester.tap(find.text('Xem báo giá'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhập địa chỉ nhận hàng'));
    await tester.pumpAndSettle();
    expect(find.text('Đặt làm địa chỉ mặc định'), findsNothing);
    await tester.typeAddress();
    await tester.tapText('Sửa địa chỉ');
    expect(find.text('Khách Vãng Lai'), findsOneWidget);
    await tester.enterText(field('Địa chỉ chi tiết *'), '9 Hoàng Sa');
    await tester.tapText('Dùng địa chỉ này');
    expect(find.text('9 Hoàng Sa'), findsOneWidget);
    expect(find.text('2 Võ Nguyên Giáp'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a number that Order refuses is caught in the form', (
    tester,
  ) async {
    await tester.open('/addresses/form');
    await tester.enterText(field('Số điện thoại *'), '0105000002');
    await tester.tapText('Dùng địa chỉ này');
    expect(find.text('Không hợp lệ'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('the service being closed to guests is told as its answer', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    tester.server.refusals['POST /checkout/quote'] = (
      403,
      'GUEST_CHECKOUT_DISABLED',
    );
    await tester.open('/cart');
    await tester.tap(find.text('Xem báo giá'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhập địa chỉ nhận hàng'));
    await tester.pumpAndSettle();
    await tester.typeAddress();
    await tester.tapText('Lấy báo giá cả giỏ');
    expect(find.textContaining('tạm ngừng nhận đơn'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a refused order leaves the visitor free to order again', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    await tester.open('/cart');
    await tester.tap(find.text('Xem báo giá'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhập địa chỉ nhận hàng'));
    await tester.pumpAndSettle();
    await tester.typeAddress();
    await tester.tapText('Lấy báo giá cả giỏ');
    tester.server.refusals['POST /checkout'] = (
      429,
      'GUEST_PENDING_ORDER_LIMIT',
    );
    await tester.tapText('Xác nhận đặt hàng');
    expect(find.text('Báo giá cả giỏ'), findsOneWidget);
    tester.server.refusals.clear();
    await tester.tapText('Xác nhận đặt hàng');
    expect(find.text('Yêu cầu đặt hàng'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('an order of the ended session says so instead of opening', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    await tester.open('/cart');
    await tester.placeOrder();
    await tester.tapText('Xem đơn hàng');
    tester.server.expireSessions();
    await tester.tapText('Tải lại đơn hàng');
    await tester.scrollUntilVisible(
      find.textContaining('đã kết thúc trên máy này'),
      -150,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.open('/track-order');
    expect(find.text('GH-1'), findsOneWidget);
    expect(find.textContaining('Phiên mua hàng đã kết thúc'), findsOneWidget);
    await tester.tap(find.text('GH-1'));
    await tester.pumpAndSettle();
    expect(find.text('Tra cứu đơn khách'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('orders and addresses of accounts still ask for sign-in', (
    tester,
  ) async {
    for (final location in [
      '/orders',
      '/orders/12345678-0000-4000-8000-000000000000',
      '/payment/12345678-0000-4000-8000-000000000000',
      '/addresses',
    ]) {
      await tester.open(location);
      expect(
        find.text('Đăng nhập để tiếp tục'),
        findsOneWidget,
        reason: location,
      );
    }
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('sign-in merges the guest cart and tells what was left out', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    await _fill(tester, 'SKU-B');
    tester.server.offSale = {'SKU-A'};
    await tester.open('/cart', signedIn: true);
    expect(find.textContaining('1 sản phẩm không thêm được'), findsOneWidget);
    expect(find.textContaining('SKU-B'), findsWidgets);
    expect(tester.server.sessions, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a failed merge is retried from the cart, even an empty one', (
    tester,
  ) async {
    await _fill(tester, 'SKU-A');
    tester.server.refusals['POST /cart'] = (503, 'CART_MERGE_UNAVAILABLE');
    await tester.open('/cart', signedIn: true);
    expect(find.text('Giỏ hàng trống'), findsOneWidget);
    tester.server.refusals.clear();
    await tester.tap(find.text('Gộp lại giỏ hàng'));
    await tester.pumpAndSettle();
    expect(find.textContaining('SKU-A'), findsWidgets);
    expect(find.text('Gộp lại giỏ hàng'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('the account page leads a visitor to orders of this device', (
    tester,
  ) async {
    await tester.open('/account');
    await tester.tapText('Tra cứu đơn khách');
    expect(find.textContaining('Chưa có đơn nào'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('mock mode lets a visitor order too', (tester) async {
    final d = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.runAsync(() async {
      final product = await d.catalogRepository.product('PROD-MX-GION-500');
      await d.cartRepository.add(product, product.variants.first, 1);
    });
    await tester.open('/cart', dependencies: d);
    await tester.tap(find.text('Xem báo giá'));
    await tester.pumpAndSettle();
    await tester.tapText('Lấy báo giá cả giỏ');
    await tester.tapText('Xác nhận đặt hàng');
    for (var i = 0; i < 2; i++) {
      await tester.tap(find.text('Kiểm tra lại yêu cầu'));
      await tester.pumpAndSettle();
    }
    await tester.tapText('Xem đơn hàng');
    expect(find.text('LOCAL-1'), findsOneWidget);
    await tester.tapText('Đơn đã đặt trên máy này');
    expect(find.text('LOCAL-1'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
