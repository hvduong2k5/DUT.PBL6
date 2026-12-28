import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';

Finder _field(String label) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.labelText == label,
);

/// A signed-in sample customer and the id of their delivered sample order.
Future<(AppDependencies, String)> _customer(WidgetTester tester) async =>
    (await tester.runAsync(() async {
      final d = RepositoryFactory.create(mode: DataSourceMode.mock);
      await d.authRepository.register(
        phoneNumber: '0912345678',
        password: 'Sample-Password-2026',
        fullName: 'Khách Thử',
        email: 'khach.thu@example.com',
      );
      final orders = await d.mvpOrdersRuntime!.repository.firstPage();
      return (d, orders.items.single.id);
    }))!;

Future<void> _open(
  WidgetTester tester,
  AppDependencies dependencies,
  String location, {
  double textScale = 1,
}) async {
  tester.view.physicalSize = const Size(393, 852);
  tester.view.devicePixelRatio = 1;
  tester.platformDispatcher.textScaleFactorTestValue = textScale;
  addTearDown(tester.view.reset);
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  await tester.pumpWidget(
    OmaApp(initialLocation: location, dependencies: dependencies),
  );
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  for (var i = 0; i < 20 && target.evaluate().isEmpty; i++) {
    await tester.drag(find.byType(ListView).first, const Offset(0, -200));
    await tester.pumpAndSettle();
  }
  await tester.ensureVisible(target.first);
  await tester.pumpAndSettle();
  await tester.tap(target.first);
  await tester.pumpAndSettle();
}

Set<AppFeature> _allBut(Set<AppFeature> off) =>
    AppFeature.values.toSet().difference(off);

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  tearDown(() => AppFeatures.current = const AppFeatures.all());

  testWidgets('preparation is a lookup without any way to send', (
    tester,
  ) async {
    final (d, order) = await _customer(tester);
    final before = (await d.returnsRepository.cases()).items.length;
    await _open(tester, d, '/after-sales/prepare');
    await _tap(tester, find.text('Tra cứu thông tin'));
    expect(find.text('Nhập mã đơn hàng.'), findsOneWidget);

    await tester.enterText(_field('Mã đơn hàng'), order);
    await _tap(tester, find.text('Tra cứu thông tin'));
    expect(find.textContaining('Đã mua: '), findsWidgets);
    expect(find.textContaining('tối đa 50'), findsOneWidget);
    expect(find.text('Gửi yêu cầu đổi trả'), findsNothing);
    expect((await d.returnsRepository.cases()).items, hasLength(before));

    await tester.enterText(_field('Mã đơn hàng'), 'khác');
    await tester.pumpAndSettle();
    expect(find.textContaining('Đã mua: '), findsNothing);
  });

  testWidgets('history lists local requests and opens a created case', (
    tester,
  ) async {
    final (d, order) = await _customer(tester);
    await _open(tester, d, '/after-sales/intakes?orderId=$order');
    // A link only fills in the order; the customer starts every lookup.
    expect(find.text('Đã tạo hồ sơ trả hàng'), findsNothing);
    await _tap(tester, find.text('Tra cứu yêu cầu'));
    expect(find.text('Đã tạo hồ sơ trả hàng'), findsNWidgets(2));
    expect(find.textContaining('Không tự gửi lại'), findsOneWidget);
    expect(find.text('Gửi lại đúng yêu cầu'), findsNothing);
    await _tap(tester, find.text('Tải lại trang này'));
    expect(find.text('Đã tạo hồ sơ trả hàng'), findsNWidgets(2));
    await _tap(tester, find.text('Mở hồ sơ đã tạo'));
    expect(find.text('Hồ sơ đổi trả'), findsOneWidget);
  });

  testWidgets('an order that is not found says so', (tester) async {
    final (d, _) = await _customer(tester);
    for (final (path, button) in [
      ('prepare', 'Tra cứu thông tin'),
      ('create', 'Tra cứu trước khi tạo'),
    ]) {
      await _open(tester, d, '/after-sales/$path?orderId=KHONG-CO');
      await _tap(tester, find.text(button));
      expect(find.byKey(const Key('return-lookup-error')), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('a standalone request needs the first-request confirmation', (
    tester,
  ) async {
    final (d, order) = await _customer(tester);
    await _open(tester, d, '/after-sales/create');
    expect(find.text('Gửi yêu cầu đổi trả'), findsNothing);
    await tester.enterText(_field('Mã đơn hàng'), order);
    await _tap(tester, find.text('Tra cứu trước khi tạo'));

    await _tap(tester, find.text('Đổi đúng sản phẩm và quy cách đã mua'));
    await _tap(tester, find.byIcon(Icons.add));
    await _tap(tester, find.byType(DropdownButtonFormField<String>));
    await tester.tap(find.text('Giao sai sản phẩm').last);
    await tester.pumpAndSettle();
    await tester.ensureVisible(_field('Mô tả tình trạng'));
    await tester.enterText(
      _field('Mô tả tình trạng'),
      'Giao nhầm quy cách so với đơn.',
    );
    await _tap(tester, find.text('Gửi yêu cầu đổi trả'));
    expect((await d.returnsRepository.cases()).items, hasLength(2));

    await _tap(tester, find.textContaining('yêu cầu đầu tiên'));
    await _tap(tester, find.text('Gửi yêu cầu đổi trả'));
    final cases = (await d.returnsRepository.cases()).items;
    expect(cases, hasLength(3));
    expect(cases.first.orderId, order);
    expect(cases.first.exchange, isNotEmpty);
    expect(find.text('Hồ sơ đổi trả'), findsOneWidget);
  });

  testWidgets('editing the order id drops what was filled in', (tester) async {
    final (d, order) = await _customer(tester);
    await _open(tester, d, '/after-sales/create?orderId=$order');
    await _tap(tester, find.text('Tra cứu trước khi tạo'));
    await _tap(tester, find.byIcon(Icons.add));
    expect(find.text('1'), findsWidgets);
    await tester.drag(find.byType(ListView).first, const Offset(0, 3000));
    await tester.pumpAndSettle();
    await tester.enterText(_field('Mã đơn hàng'), '$order ');
    await tester.pumpAndSettle();
    expect(find.text('Gửi yêu cầu đổi trả'), findsNothing);
    await _tap(tester, find.text('Tra cứu trước khi tạo'));
    expect(find.text('1'), findsNothing);
  });

  testWidgets('the exchange choice follows its own flag', (tester) async {
    AppFeatures.current = AppFeatures.only(
      _allBut({AppFeature.returnExchange}),
    );
    final (d, order) = await _customer(tester);
    await _open(tester, d, '/after-sales/create?orderId=$order');
    await _tap(tester, find.text('Tra cứu trước khi tạo'));
    expect(find.byIcon(Icons.add), findsWidgets);
    expect(find.text('Đổi đúng sản phẩm và quy cách đã mua'), findsNothing);
  });

  testWidgets('the case list and the order lead to the three screens', (
    tester,
  ) async {
    final (d, order) = await _customer(tester);
    for (final (entry, title) in [
      ('Tạo yêu cầu trả hàng mới', 'Tra cứu trước khi tạo'),
      ('Chuẩn bị yêu cầu trả hàng', 'Tra cứu thông tin'),
      ('Tra cứu yêu cầu đã gửi', 'Tra cứu yêu cầu'),
    ]) {
      await _open(tester, d, '/after-sales');
      await _tap(tester, find.text(entry));
      expect(find.text(title), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }
    await _open(tester, d, '/orders/$order');
    await _tap(tester, find.text('Chuẩn bị yêu cầu trả hàng'));
    expect(find.text(order), findsOneWidget);
  });

  testWidgets('switched off tools leave the main flow as it was', (
    tester,
  ) async {
    AppFeatures.current = AppFeatures.only(
      _allBut({
        AppFeature.returnOptions,
        AppFeature.returnIntakeHistory,
        AppFeature.returnCreate,
      }),
    );
    final (d, order) = await _customer(tester);
    await _open(tester, d, '/after-sales');
    expect(find.textContaining('Cần bổ sung thông tin'), findsOneWidget);
    expect(find.text('Tạo yêu cầu trả hàng mới'), findsNothing);
    expect(find.text('Chuẩn bị yêu cầu trả hàng'), findsNothing);
    expect(find.text('Tra cứu yêu cầu đã gửi'), findsNothing);
    await tester.pumpWidget(const SizedBox());
    for (final path in ['create', 'prepare', 'intakes']) {
      await _open(tester, d, '/after-sales/$path');
      expect(find.byKey(const Key('feature-unavailable')), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }
    await _open(tester, d, '/orders/$order/after-sales/request');
    expect(find.text('Yêu cầu đổi trả & hoàn tiền'), findsOneWidget);
    expect(_field('Mã đơn hàng'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('Gửi yêu cầu đổi trả'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.textContaining('yêu cầu đầu tiên'), findsNothing);
    expect(find.text('Bạn muốn xử lý thế nào?'), findsNothing);
  });

  testWidgets('signed-out visitors are asked to sign in first', (tester) async {
    final d = RepositoryFactory.create(mode: DataSourceMode.mock);
    for (final path in ['create', 'prepare', 'intakes']) {
      await _open(tester, d, '/after-sales/$path');
      expect(find.text('Đăng nhập để tiếp tục'), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('large text fits on a small phone', (tester) async {
    final (d, order) = await _customer(tester);
    for (final (path, button) in [
      ('prepare', 'Tra cứu thông tin'),
      ('intakes', 'Tra cứu yêu cầu'),
      ('create', 'Tra cứu trước khi tạo'),
    ]) {
      await _open(tester, d, '/after-sales/$path?orderId=$order', textScale: 2);
      await _tap(tester, find.text(button));
      await tester.drag(find.byType(ListView).first, const Offset(0, -3000));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    }
  });
}
