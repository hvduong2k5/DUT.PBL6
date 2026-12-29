import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';
import '../../support/guest_server.dart';
import '../auth/identity_ui_test.dart' show field;
import 'mvp_purchase_test.dart' show addressJson;
import 'mvp_quote_navigation_test.dart' show login, seedCart;
import 'voucher_ui_test.dart' show QuotePageTester;

const _cod = 'Thanh toán khi nhận hàng (COD)';
const _vietqr = 'Chuyển khoản VietQR';

Map<Object?, Object?> _last(GuestServer server, String path) =>
    server.requests.lastWhere((r) => r.uri.path.endsWith(path)).data as Map;

int _quotes(GuestServer server) =>
    server.requests.where((r) => r.uri.path.endsWith('/checkout/quote')).length;

void main() {
  setUp(() {
    AppFeatures.current = AppFeatures.resolve(
      DataSourceMode.backend,
      defines: const {},
    );
    addTearDown(() => AppFeatures.current = const AppFeatures.all());
  });

  group('quote page', () {
    testWidgets('a customer orders with cash on delivery', (tester) async {
      final server = await tester.openQuote();
      await tester.show(find.text(_vietqr));
      await tester.tapText(_cod);
      // Nothing was quoted yet, so choosing alone sends nothing.
      expect(_quotes(server), 0);
      await tester.tapText('Lấy báo giá cả giỏ');
      expect(_last(server, '/checkout/quote')['payment_method'], 'COD');
      await tester.show(find.textContaining('trả 65.000đ khi nhận hàng'));

      await tester.tapText('Xác nhận đặt hàng');
      expect(_last(server, '/checkout')['payment_method'], 'COD');
      await tester.tap(find.text('Kiểm tra lại yêu cầu'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Bạn trả tiền khi nhận hàng'), findsOneWidget);
      await tester.tapText('Xem đơn hàng');
      await tester.show(find.text('Đã xác nhận COD'));
      await tester.show(find.text('Phương thức: $_cod'));
      await tester.show(find.text('Tình trạng tiền: Thu khi giao hàng'));
      await tester.expectAmount('Tổng đơn', '65.000đ');
      expect(find.text('Xem thanh toán'), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('bank transfer stays the default and leads to payment', (
      tester,
    ) async {
      final server = await tester.openQuote();
      await tester.tapText('Lấy báo giá cả giỏ');
      expect(_last(server, '/checkout/quote')['payment_method'], 'VIETQR');
      await tester.tapText('Xác nhận đặt hàng');
      await tester.tap(find.text('Kiểm tra lại yêu cầu'));
      await tester.pumpAndSettle();
      await tester.tapText('Xem đơn hàng');
      await tester.show(find.text('Phương thức: $_vietqr'));
      await tester.show(find.text('Xem thanh toán'));
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('changing the method replaces the quote at once', (
      tester,
    ) async {
      final server = await tester.openQuote();
      await tester.tapText('Lấy báo giá cả giỏ');
      await tester.tapText(_cod);
      expect(_quotes(server), 2);
      expect(_last(server, '/checkout/quote')['payment_method'], 'COD');
      await tester.tapText('Lấy báo giá mới');
      expect(_last(server, '/checkout/quote')['payment_method'], 'COD');
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('a code waits while cash on delivery is chosen', (
      tester,
    ) async {
      final server = await tester.openQuote();
      await tester.apply('WELCOME');
      await tester.tapText(_cod);
      expect(_last(server, '/checkout/quote'), isNot(contains('voucher_code')));
      await tester.expectAmount('Tổng báo giá', '65.000đ');
      await tester.show(find.textContaining('chỉ dùng được khi chuyển khoản'));
      expect(field('Mã ưu đãi'), findsNothing);
      await tester.tapText('Xác nhận đặt hàng');
      expect(server.orders, hasLength(1));
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('the code returns with bank transfer', (tester) async {
      final server = await tester.openQuote();
      await tester.apply('WELCOME');
      await tester.tapText(_cod);
      await tester.tapText(_vietqr);
      expect(_last(server, '/checkout/quote')['voucher_code'], 'WELCOME');
      await tester.expectAmount('Tổng báo giá', '55.000đ');
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('a refused method leaves the other one a tap away', (
      tester,
    ) async {
      final server = await tester.openQuote();
      server.codEnabled = false;
      await tester.tapText(_cod);
      await tester.tapText('Lấy báo giá cả giỏ');
      await tester.show(find.textContaining('chưa nhận thanh toán khi nhận'));
      expect(find.text('Xác nhận đặt hàng'), findsNothing);
      expect(find.text('Đăng nhập'), findsNothing);
      await tester.tapText(_vietqr);
      await tester.expectAmount('Tổng báo giá', '65.000đ');
      expect(
        find.textContaining('chưa nhận thanh toán khi nhận'),
        findsNothing,
      );
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('a visitor orders with cash on delivery', (tester) async {
      final server = await tester.openQuote(signedIn: false);
      await tester.tapText(_cod);
      await tester.tapText('Lấy báo giá cả giỏ');
      await tester.tapText('Xác nhận đặt hàng');
      await tester.tap(find.text('Kiểm tra lại yêu cầu'));
      await tester.pumpAndSettle();
      await tester.tapText('Xem đơn hàng');
      await tester.show(find.text('Đã xác nhận COD'));
      // Payment access is only for transfers.
      expect(server.grantsIssued, 0);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('a visitor refused a method can switch or sign in', (
      tester,
    ) async {
      final server = await tester.openQuote(signedIn: false);
      server.guestCodEnabled = false;
      await tester.tapText(_cod);
      await tester.tapText('Lấy báo giá cả giỏ');
      await tester.show(find.textContaining('khi chưa đăng nhập'));
      await tester.show(find.text('Đăng nhập'));
      await tester.tapText(_vietqr);
      await tester.expectAmount('Tổng báo giá', '65.000đ');
      await tester.pumpWidget(const SizedBox.shrink());
    });
  });

  test('the method survives a reload and another address', () async {
    final server = GuestServer()
      ..carts['customer'] = {'SKU-A': 1}
      ..revisions['customer'] = 1
      ..addresses = [
        addressJson('a'),
        {...addressJson('b'), 'is_default': false},
      ];
    final d = guestServerDependencies(server, signedIn: true);
    await d.authRepository.restoreSession();
    final cubit = MvpQuoteCubit(d.mvpPurchaseRepository!);
    addTearDown(cubit.close);
    await cubit.load();
    cubit.selectPayment(PaymentMethod.cod);
    cubit.selectAddress('b');
    await cubit.refreshQuote();
    expect(cubit.state.quote?.paymentMethod, 'COD');
    expect(cubit.state.paymentMethod, PaymentMethod.cod);
  });

  test('sample data places a cash order that needs no payment', () async {
    final d = RepositoryFactory.create(mode: DataSourceMode.mock);
    await login(d);
    await seedCart(d);
    final purchase = d.mvpPurchaseRepository!;
    final quote = await purchase.quote(
      cartRevision: (await purchase.cart()).revision,
      addressId: (await purchase.savedAddresses()).first.id,
      paymentMethod: PaymentMethod.cod,
    );
    expect(quote.paymentMethod, 'COD');
    final checkout = d.mvpCheckoutRuntime!.repository;
    var operation = await checkout.accept(
      MvpCheckoutInput.fromQuote(quote),
      key: 'cash-order-key-0001',
    );
    while (!operation.terminal) {
      operation = await checkout.operation(operation.id);
    }
    final order = await d.mvpOrdersRuntime!.repository.order(
      operation.orderId!,
    );
    expect(order.status, 'CONFIRMED_COD');
    expect(order.canPay, isFalse);
  });
}
