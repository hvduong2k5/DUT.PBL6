import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/checkout/data/mock_checkout_repository.dart';
import 'package:mobile_app/features/checkout/domain/checkout_location.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/checkout_repository.dart';
import 'package:mobile_app/features/checkout/presentation/checkout_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/order_confirmation_page.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import '../../support/guest_server.dart';
import '../auth/identity_ui_test.dart' show field, phoneViewport;
import 'mvp_purchase_test.dart' show addressJson;
import 'mvp_quote_navigation_test.dart' show seedCart;

const _typedAddress = Address(
  id: 'typed',
  recipientName: 'Khách Vãng Lai',
  phoneNumber: '0905000002',
  streetAddress: '2 Võ Nguyên Giáp',
  ward: 'Phường Sơn Trà',
  province: 'Thành phố Đà Nẵng',
  wardCode: '20194',
  provinceCode: '48',
);
final _code = field('Mã ưu đãi');
final _list = find.byType(Scrollable).first;

extension QuotePageTester on WidgetTester {
  Future<void> show(Finder finder, [double step = 120]) async {
    // Starts from the top, so earlier steps cannot leave the target behind.
    widget<Scrollable>(_list).controller?.jumpTo(0);
    state<ScrollableState>(_list).position.jumpTo(0);
    await pumpAndSettle();
    await scrollUntilVisible(finder, step, scrollable: _list);
    await ensureVisible(finder);
    await pumpAndSettle();
  }

  Future<void> tapText(String text) async {
    await show(find.text(text));
    await tap(find.text(text));
    await pumpAndSettle();
  }

  Future<void> apply(String code) async {
    await show(_code);
    await enterText(_code, code);
    await tapText('Áp mã');
  }

  Future<void> expectAmount(String label, String amount) async {
    await show(find.text(label));
    expect(
      find.descendant(
        of: find.ancestor(of: find.text(label), matching: find.byType(Row)),
        matching: find.text(amount),
      ),
      findsOneWidget,
      reason: label,
    );
  }

  Future<GuestServer> openQuote({bool signedIn = true}) async {
    phoneViewport(this);
    final server = GuestServer()
      ..vouchers['WELCOME'] = ('FIXED_AMOUNT', 10000, 0)
      ..vouchers['FREESHIP'] = ('FREE_SHIPPING', 15000, 0)
      ..vouchers['BIG'] = ('FIXED_AMOUNT', 10000, 1000000)
      ..addresses = [
        addressJson('a'),
        {...addressJson('b'), 'is_default': false, 'recipient_name': 'Second'},
      ];
    if (signedIn) {
      server.carts['customer'] = {'SKU-A': 2};
      server.revisions['customer'] = 1;
    } else {
      await runAsync(() async {
        final d = guestServerDependencies(server);
        final product = await d.catalogRepository.product('P-SKU-A');
        await d.cartRepository.add(product, product.variants.first, 2);
      });
    }
    final d = guestServerDependencies(server, signedIn: signedIn);
    if (!signedIn) await d.addressRepository.save(_typedAddress);
    await pumpWidget(
      OmaApp(
        key: UniqueKey(),
        initialLocation: '/checkout/quote',
        dependencies: d,
      ),
    );
    await pumpAndSettle();
    return server;
  }
}

Map<Object?, Object?> _lastQuote(GuestServer server) =>
    server.requests
            .lastWhere((r) => r.uri.path.endsWith('/checkout/quote'))
            .data
        as Map;

void main() {
  setUp(() {
    AppFeatures.current = AppFeatures.resolve(
      DataSourceMode.backend,
      defines: const {},
    );
    addTearDown(() => AppFeatures.current = const AppFeatures.all());
  });

  testWidgets('a customer applies, removes and orders with a code', (
    tester,
  ) async {
    final server = await tester.openQuote();
    await tester.apply('welcome');
    await tester.expectAmount('Tiền hàng', '50.000đ');
    await tester.expectAmount('Phí giao hàng', '15.000đ');
    await tester.expectAmount('Giảm tiền hàng', '−10.000đ');
    await tester.expectAmount('Tổng báo giá', '55.000đ');
    expect(find.text('Giảm phí giao hàng'), findsNothing);
    await tester.show(find.text('Đã áp dụng mã WELCOME.'));

    await tester.tapText('Gỡ mã');
    await tester.expectAmount('Tổng báo giá', '65.000đ');
    expect(find.text('Giảm tiền hàng'), findsNothing);
    expect(_lastQuote(server), isNot(contains('voucher_code')));

    await tester.apply('FREESHIP');
    await tester.expectAmount('Giảm phí giao hàng', '−15.000đ');
    await tester.expectAmount('Tổng báo giá', '50.000đ');

    await tester.tapText('Xác nhận đặt hàng');
    await tester.tap(find.text('Kiểm tra lại yêu cầu'));
    await tester.pumpAndSettle();
    await tester.tapText('Xem đơn hàng');
    await tester.expectAmount('Giảm phí giao hàng', '−15.000đ');
    await tester.expectAmount('Tổng đơn', '50.000đ');
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a refused code explains itself and blocks ordering', (
    tester,
  ) async {
    await tester.openQuote();
    await tester.tapText('Lấy báo giá cả giỏ');
    await tester.apply('BIG');
    await tester.show(find.textContaining('giá trị tối thiểu'));
    expect(find.text('Xác nhận đặt hàng'), findsNothing);
    expect(find.text('Tổng báo giá'), findsNothing);
    // Correcting the code needs no detour.
    await tester.apply('WELCOME');
    await tester.expectAmount('Tổng báo giá', '55.000đ');
    expect(find.textContaining('giá trị tối thiểu'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a typed code counts when the quote button is used', (
    tester,
  ) async {
    await tester.openQuote();
    await tester.show(_code);
    await tester.enterText(_code, 'welcome');
    await tester.tapText('Lấy báo giá cả giỏ');
    await tester.expectAmount('Tổng báo giá', '55.000đ');
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a typed code is priced before the order can be placed', (
    tester,
  ) async {
    final server = await tester.openQuote();
    await tester.tapText('Lấy báo giá cả giỏ');
    await tester.show(_code);
    await tester.enterText(_code, 'welcome');
    await tester.tapText('Xác nhận đặt hàng');
    expect(server.orders, isEmpty);
    await tester.expectAmount('Tổng báo giá', '55.000đ');
    await tester.tapText('Xác nhận đặt hàng');
    expect(server.orders, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('another address requotes at once and keeps the code', (
    tester,
  ) async {
    final server = await tester.openQuote();
    await tester.apply('WELCOME');
    await tester.show(find.byType(DropdownButtonFormField<String>));
    await tester.tap(find.byType(DropdownButtonFormField<String>));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Second').last);
    await tester.pumpAndSettle();
    expect(_lastQuote(server)['shipping_address_id'], 'b');
    expect(_lastQuote(server)['voucher_code'], 'WELCOME');
    await tester.expectAmount('Tổng báo giá', '55.000đ');
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a visitor is told to sign in, and can', (tester) async {
    final server = await tester.openQuote(signedIn: false);
    await tester.apply('WELCOME');
    expect(_lastQuote(server)['voucher_code'], 'WELCOME');
    await tester.show(find.textContaining('chỉ dùng được khi đăng nhập'));
    await tester.tapText('Đăng nhập để dùng mã');
    expect(find.text('Báo giá cả giỏ'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a store without vouchers says so to everyone', (tester) async {
    for (final signedIn in [true, false]) {
      (await tester.openQuote(signedIn: signedIn)).vouchersEnabled = false;
      await tester.apply('WELCOME');
      await tester.show(find.textContaining('chưa nhận mã ưu đãi'));
      expect(find.text('Đăng nhập để dùng mã'), findsNothing);
      await tester.tapText('Gỡ mã');
      await tester.expectAmount('Tổng báo giá', '65.000đ');
    }
    await tester.pumpWidget(const SizedBox.shrink());
  });

  group('older checkout', () {
    Future<(CheckoutCubit, _Checkout)> filled() async {
      final d = RepositoryFactory.create(mode: DataSourceMode.mock);
      await seedCart(d);
      final repository = _Checkout();
      final cubit = CheckoutCubit(repository, await d.cartRepository.getCart());
      addTearDown(cubit.close);
      await cubit.loadLocations();
      cubit
        ..setName('Nguyễn Văn An')
        ..setPhone('0905123456')
        ..setStreetAddress('123 Lê Duẩn')
        ..setProvince('Thành phố Huế')
        ..setWard('Phường Thuận Hòa');
      return (cubit, repository);
    }

    test(
      'sends the code; a retry keeps the key, a new code does not',
      () async {
        final (cubit, repository) = await filled();
        cubit.setVoucher(' welcome ');
        repository.failure = const Failure(
          kind: FailureKind.validation,
          code: 'VOUCHER_NOT_APPLICABLE',
          message: 'Mã không áp dụng được.',
        );
        await cubit.submit();
        expect(repository.sent.last.$1.voucherCode, 'WELCOME');
        expect(cubit.state.status, CheckoutStatus.failure);
        expect(
          cubit.state.fieldErrors['voucherCode'],
          'Mã không áp dụng được.',
        );
        await cubit.submit();
        expect(repository.sent[1].$2, repository.sent[0].$2);
        repository.failure = null;
        cubit.setVoucher('');
        await cubit.submit();
        expect(repository.sent.last.$1.voucherCode, isNull);
        expect(repository.sent.last.$2, isNot(repository.sent[0].$2));
        expect(cubit.state.status, CheckoutStatus.success);
      },
    );

    test('a malformed code is not sent', () async {
      final (cubit, repository) = await filled();
      cubit.setVoucher('a b');
      await cubit.submit();
      expect(cubit.state.fieldErrors, contains('voucherCode'));
      expect(repository.sent, isEmpty);
    });

    testWidgets('the form takes a code', (tester) async {
      phoneViewport(tester);
      final d = RepositoryFactory.create(
        mode: DataSourceMode.mock,
        localMvpCheckout: false,
      );
      await tester.runAsync(() => seedCart(d));
      await tester.pumpWidget(
        OmaApp(initialLocation: '/cart', dependencies: d),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Thanh toán'));
      await tester.pumpAndSettle();
      await tester.show(_code);
      await tester.enterText(_code, 'WELCOME');
      expect(find.textContaining('chưa khả dụng'), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('the confirmation shows what the server took off', (
      tester,
    ) async {
      final d = RepositoryFactory.create(mode: DataSourceMode.mock);
      final cart = CartCubit(d.cartRepository);
      addTearDown(cart.close);
      for (final (discount, shown) in [(10000, true), (0, false)]) {
        await tester.pumpWidget(
          MaterialApp(
            home: BlocProvider.value(
              value: cart,
              child: OrderConfirmationPage(
                orderId: 'ORD-1',
                confirmation: OrderConfirmation(
                  orderId: 'ORD-1',
                  status: 'PENDING_PAYMENT',
                  total: Money.vnd(335000),
                  discount: Money.vnd(discount),
                ),
              ),
            ),
          ),
        );
        expect(
          find.text('Đã giảm 10.000đ'),
          shown ? findsOneWidget : findsNothing,
        );
      }
    });
  });

  testWidgets('the offers page points to where a code is used', (tester) async {
    AppFeatures.current = const AppFeatures.all();
    phoneViewport(tester);
    await tester.pumpWidget(
      OmaApp(
        initialLocation: '/promotions',
        dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
      ),
    );
    await tester.pumpAndSettle();
    await tester.show(find.textContaining('Nhập mã khi xem báo giá'));
    expect(find.textContaining('chưa khả dụng'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

class _Checkout implements CheckoutRepository {
  final sent = <(CheckoutDraft, String)>[];
  Failure? failure;
  @override
  Future<List<CheckoutProvince>> locations() =>
      MockCheckoutRepository().locations();
  @override
  Future<OrderConfirmation> submit(
    CheckoutDraft draft, {
    required String idempotencyKey,
  }) async {
    sent.add((draft, idempotencyKey));
    if (failure case final failure?) throw ApiException(failure);
    return OrderConfirmation(
      orderId: 'ORD-1',
      status: 'CONFIRMED',
      total: draft.cart.subtotal,
    );
  }
}
