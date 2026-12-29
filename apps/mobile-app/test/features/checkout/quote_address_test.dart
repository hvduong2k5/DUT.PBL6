import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/theme/app_theme.dart';
import 'package:mobile_app/features/account/data/in_memory_address_repository.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/account/domain/address_repository.dart';
import 'package:mobile_app/features/account/presentation/address_form_page.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/checkout_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_page.dart';
import 'mvp_quote_navigation_test.dart' show login, seedCart;

/// Quotes read the same address book that the address form writes.
class _Purchase implements MvpPurchaseRepository {
  _Purchase(this.inner, this.book);
  final MvpPurchaseRepository inner;
  final AddressRepository book;
  @override
  Future<MvpCart> cart() => inner.cart();
  @override
  Future<List<MvpSavedAddress>> savedAddresses() async => [
    for (final address in await book.addresses())
      MvpSavedAddress.fromJson({
        'id': address.id,
        'recipient_name': address.recipientName,
        'phone_number': address.phoneNumber,
        'street_address': address.streetAddress,
        'province_code': address.provinceCode,
        'ward_code': address.wardCode,
        'province_name': address.province,
        'ward_name': address.ward,
        'is_default': address.isDefault,
      }),
  ];
  @override
  Future<MvpQuote> quote({
    required int cartRevision,
    required String addressId,
    String? voucherCode,
    PaymentMethod paymentMethod = PaymentMethod.vietqr,
  }) => inner.quote(
    cartRevision: cartRevision,
    addressId: addressId,
    voucherCode: voucherCode,
    paymentMethod: paymentMethod,
  );
}

const _home = Address(
  id: 'home',
  recipientName: 'Lan',
  phoneNumber: '0905000001',
  streetAddress: '1 Lê Lợi',
  ward: 'Phường Vỹ Dạ',
  province: 'Thành phố Huế',
  provinceCode: 'HUE',
  wardCode: 'VY-DA',
  isDefault: true,
);

Future<MvpQuoteCubit> _open(WidgetTester tester, List<Address> saved) async {
  tester.view.physicalSize = const Size(390, 1000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final d = RepositoryFactory.create(mode: DataSourceMode.mock);
  final book = InMemoryAddressRepository(principal: () => 'new-customer');
  await tester.runAsync(() async {
    await login(d);
    await seedCart(d);
    for (final address in saved) {
      await book.save(address);
    }
  });
  final cubit = MvpQuoteCubit(_Purchase(d.mvpPurchaseRepository!, book));
  addTearDown(cubit.close);
  await cubit.load();
  await tester.pumpWidget(
    MultiRepositoryProvider(
      providers: [
        RepositoryProvider<AddressRepository>.value(value: book),
        RepositoryProvider<CheckoutRepository>.value(
          value: d.checkoutRepository,
        ),
      ],
      child: MaterialApp.router(
        theme: AppTheme.light,
        routerConfig: GoRouter(
          routes: [
            GoRoute(
              path: '/',
              builder: (_, _) =>
                  BlocProvider.value(value: cubit, child: const MvpQuotePage()),
            ),
            GoRoute(
              path: AppRoutes.addressForm,
              builder: (_, _) => const AddressFormPage(),
            ),
          ],
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return cubit;
}

Finder _field(String label) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.labelText == label,
);

Future<void> _choose(WidgetTester tester, String label, String value) async {
  await tester.tap(find.text(label));
  await tester.pumpAndSettle();
  await tester.tap(find.text(value).last);
  await tester.pumpAndSettle();
}

Future<void> _fillAndSave(WidgetTester tester) async {
  await tester.enterText(_field('Họ và tên *'), 'Minh');
  await tester.enterText(_field('Số điện thoại *'), '0905000002');
  await _choose(tester, 'Tỉnh/Thành phố *', 'Thành phố Đà Nẵng');
  await _choose(tester, 'Phường/Xã *', 'Phường Sơn Trà');
  await tester.enterText(_field('Địa chỉ chi tiết *'), '2 Võ Nguyên Giáp');
  await tester.tap(find.text('Lưu địa chỉ'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a first address is added without leaving the quote', (
    tester,
  ) async {
    final cubit = await _open(tester, const []);
    expect(find.text('Chưa có địa chỉ giao hàng'), findsOneWidget);
    await tester.tap(find.text('Thêm địa chỉ'));
    await tester.pumpAndSettle();
    await _fillAndSave(tester);
    expect(find.text('Báo giá cả giỏ'), findsOneWidget);
    expect(cubit.state.status, MvpQuoteStatus.editing);
    expect(find.text('2 Võ Nguyên Giáp'), findsOneWidget);
    expect(find.text('Phường Sơn Trà, Thành phố Đà Nẵng'), findsOneWidget);
  });

  testWidgets('another address becomes the chosen one', (tester) async {
    final cubit = await _open(tester, const [_home]);
    expect(cubit.state.addressId, 'home');
    await tester.tap(find.text('Thêm địa chỉ khác'));
    await tester.pumpAndSettle();
    await _fillAndSave(tester);
    expect(cubit.state.addresses, hasLength(2));
    expect(cubit.state.addressId, isNot('home'));
    expect(find.text('2 Võ Nguyên Giáp'), findsOneWidget);
  });

  testWidgets('leaving the form changes nothing', (tester) async {
    final cubit = await _open(tester, const [_home]);
    final before = cubit.state;
    await tester.tap(find.text('Thêm địa chỉ khác'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Quay lại'));
    await tester.pumpAndSettle();
    expect(cubit.state, same(before));
  });
}
