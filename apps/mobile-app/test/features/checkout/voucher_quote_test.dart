import 'dart:async';
import 'package:dio/dio.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/checkout/data/local_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/data/rest_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import '../../support/guest_server.dart';
import 'mvp_purchase_test.dart' show addressJson, cartJson, quoteJson;
import 'mvp_quote_navigation_test.dart' show login, seedCart;

class _Repository extends Mock implements MvpPurchaseRepository {}

final _now = DateTime.utc(2026, 10, 31);

Map<String, dynamic> _discounted({
  String code = 'WELCOME',
  int merchandise = 10000,
  int shipping = 0,
}) => {
  ...quoteJson(),
  'voucher_code': code,
  'merchandise_discount': merchandise,
  'shipping_discount': shipping,
  'final_amount': 112000 - merchandise - shipping,
};

/// A repository whose server answers every quote with [body].
(RestMvpPurchaseRepository, List<RequestOptions>) _rest(
  Map<String, dynamic> body, {
  int status = 200,
}) {
  final requests = <RequestOptions>[];
  final dio = Dio(BaseOptions(baseUrl: 'http://localhost'));
  dio.interceptors.add(
    InterceptorsWrapper(
      onRequest: (o, h) {
        requests.add(o);
        final response = Response(
          requestOptions: o,
          statusCode: status,
          data: body,
        );
        status < 400
            ? h.resolve(response)
            : h.reject(
                DioException(
                  requestOptions: o,
                  type: DioExceptionType.badResponse,
                  response: response,
                ),
              );
      },
    ),
  );
  return (RestMvpPurchaseRepository(ApiClient(dio: dio)), requests);
}

ApiException _refusal(
  String code, [
  FailureKind kind = FailureKind.validation,
]) => ApiException(Failure(kind: kind, message: 'refused $code', code: code));

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  group('REST quote', () {
    test('sends the trimmed, upper-case code', () async {
      final (repo, requests) = _rest(_discounted());
      final quote = await repo.quote(
        cartRevision: 4,
        addressId: 'a',
        voucherCode: ' welcome ',
      );
      expect(requests.single.data, {
        'cart_revision': 4,
        'payment_method': 'VIETQR',
        'shipping_address_id': 'a',
        'voucher_code': 'WELCOME',
      });
      expect(quote.voucherCode, 'WELCOME');
      expect(quote.merchandiseDiscount.units, BigInt.from(10000));
      expect(quote.shippingDiscount.units, BigInt.zero);
      expect(quote.total.units, BigInt.from(102000));
    });

    test('leaves the field out without a code', () async {
      for (final code in [null, '', '   ']) {
        // Order answers an empty code when none was applied.
        final (repo, requests) = _rest({...quoteJson(), 'voucher_code': ''});
        final quote = await repo.quote(
          cartRevision: 4,
          addressId: 'a',
          voucherCode: code,
        );
        expect(requests.single.data as Map, isNot(contains('voucher_code')));
        expect(quote.voucherCode, isNull);
        expect(quote.merchandiseDiscount.units, BigInt.zero);
      }
    });

    test('refuses a quote for another code or with other totals', () async {
      for (final body in [
        quoteJson(),
        _discounted(code: 'OTHER'),
        {..._discounted(), 'final_amount': 112000},
        _discounted(shipping: 20000),
      ]) {
        final (repo, _) = _rest(body);
        await expectLater(
          repo.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
          throwsFormatException,
        );
      }
      final (repo, _) = _rest(_discounted());
      await expectLater(
        repo.quote(cartRevision: 4, addressId: 'a'),
        throwsFormatException,
      );
    });

    test('explains each refusal in Vietnamese', () async {
      for (final (code, words) in [
        ('VOUCHER_NOT_APPLICABLE', 'giá trị tối thiểu'),
        ('INVALID_VOUCHER_INPUT', 'đăng nhập'),
        ('VOUCHER_FEATURE_DISABLED', 'chưa nhận mã'),
        ('ZERO_PAYMENT_NOT_SUPPORTED', '0đ'),
        ('PROMOTION_UNAVAILABLE', 'thử lại'),
      ]) {
        final (repo, _) = _rest({
          'code': code,
          'message': 'The guest request could not be completed.',
        }, status: 422);
        await expectLater(
          repo.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
          throwsA(
            isA<ApiException>().having(
              (e) => e.failure.message,
              code,
              contains(words),
            ),
          ),
        );
      }
    });
  });

  group('cubit', () {
    late _Repository r;
    late MvpQuoteCubit c;
    setUp(() async {
      r = _Repository();
      when(r.cart).thenAnswer((_) async => MvpCart.fromJson(cartJson()));
      when(r.savedAddresses).thenAnswer(
        (_) async => [
          MvpSavedAddress.fromJson(addressJson('a')),
          MvpSavedAddress.fromJson(addressJson('b')),
        ],
      );
      when(
        () => r.quote(cartRevision: 4, addressId: 'a'),
      ).thenAnswer((_) async => MvpQuote.fromJson(quoteJson()));
      when(
        () => r.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
      ).thenAnswer((_) async => MvpQuote.fromJson(_discounted()));
      c = MvpQuoteCubit(r, now: () => _now);
      addTearDown(c.close);
      await c.load();
    });

    test('applying quotes with the code, removing quotes without it', () async {
      await c.applyVoucher(' welcome ');
      expect(c.state.status, MvpQuoteStatus.ready);
      expect(c.state.voucherCode, 'WELCOME');
      expect(c.state.quote!.total.units, BigInt.from(102000));
      await c.removeVoucher();
      expect(c.state.voucherCode, isNull);
      expect(c.state.quote!.total.units, BigInt.from(112000));
    });

    test('a malformed code never reaches the server', () async {
      for (final code in ['', 'ab', 'GIẢM10', 'A' * 51]) {
        await c.applyVoucher(code);
        expect(c.state.voucherFailure, isNotNull, reason: code);
        expect(c.state.status, MvpQuoteStatus.editing);
      }
      verifyNever(
        () => r.quote(
          cartRevision: any(named: 'cartRevision'),
          addressId: any(named: 'addressId'),
          voucherCode: any(named: 'voucherCode'),
        ),
      );
    });

    test('a refused code keeps the page but leaves nothing to order', () async {
      await c.requestQuote();
      when(
        () => r.quote(cartRevision: 4, addressId: 'a', voucherCode: 'EXPIRED'),
      ).thenThrow(_refusal('VOUCHER_NOT_APPLICABLE'));
      await c.applyVoucher('expired');
      expect(c.state.status, MvpQuoteStatus.editing);
      expect(c.state.quote, isNull);
      expect(c.state.cart, isNotNull);
      expect(c.state.voucherFailure!.message, 'refused VOUCHER_NOT_APPLICABLE');
      // Quoting again asks for the same code instead of quietly dropping it.
      await c.requestQuote();
      expect(c.state.quote, isNull);
      await c.applyVoucher('welcome');
      expect(c.state.voucherFailure, isNull);
      expect(c.state.quote!.voucherCode, 'WELCOME');
    });

    test(
      'an unavailable promotion service keeps the code for a retry',
      () async {
        when(
          () =>
              r.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
        ).thenThrow(_refusal('PROMOTION_UNAVAILABLE', FailureKind.server));
        await c.applyVoucher('WELCOME');
        expect(c.state.status, MvpQuoteStatus.editing);
        expect(c.state.voucherCode, 'WELCOME');
        expect(c.state.voucherFailure, isNotNull);
      },
    );

    test('other failures are not blamed on the code, which survives', () async {
      when(
        () => r.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
      ).thenThrow(_refusal('VERSION_CONFLICT', FailureKind.conflict));
      await c.applyVoucher('WELCOME');
      expect(c.state.status, MvpQuoteStatus.failure);
      expect(c.state.voucherFailure, isNull);
      when(
        r.cart,
      ).thenAnswer((_) async => MvpCart.fromJson(cartJson(revision: 5)));
      when(
        () => r.quote(cartRevision: 5, addressId: 'a', voucherCode: 'WELCOME'),
      ).thenAnswer(
        (_) async => MvpQuote.fromJson({..._discounted(), 'cart_revision': 5}),
      );
      await c.refreshQuote();
      expect(c.state.quote!.voucherCode, 'WELCOME');
      expect(c.state.quote!.cartRevision, 5);
    });

    test('another address is quoted with the same code', () async {
      when(
        () => r.quote(cartRevision: 4, addressId: 'b', voucherCode: 'WELCOME'),
      ).thenAnswer(
        (_) async =>
            MvpQuote.fromJson({..._discounted(), 'source_address_id': 'b'}),
      );
      await c.applyVoucher('WELCOME');
      c.selectAddress('b');
      expect(c.state.quote, isNull);
      expect(c.state.voucherCode, 'WELCOME');
      await c.requestQuote();
      expect(c.state.quote!.voucherCode, 'WELCOME');
      expect(c.state.quote!.sourceAddressId, 'b');
    });

    test('a quote that lost the code is not offered', () async {
      when(
        () => r.quote(cartRevision: 4, addressId: 'a', voucherCode: 'WELCOME'),
      ).thenAnswer((_) async => MvpQuote.fromJson(quoteJson()));
      await c.applyVoucher('WELCOME');
      expect(c.state.quote, isNull);
      expect(c.state.status, MvpQuoteStatus.failure);
    });

    test('nothing changes while a quote is on its way', () async {
      final pending = Completer<MvpQuote>();
      when(
        () => r.quote(cartRevision: 4, addressId: 'a'),
      ).thenAnswer((_) => pending.future);
      final first = c.requestQuote();
      await c.applyVoucher('WELCOME');
      await c.removeVoucher();
      expect(c.state.voucherCode, isNull);
      pending.complete(MvpQuote.fromJson(quoteJson()));
      await first;
      expect(c.state.status, MvpQuoteStatus.ready);
    });
  });

  test('a visitor code goes out with the typed address', () async {
    final server = GuestServer()
      ..vouchers['WELCOME'] = ('FIXED_AMOUNT', 10000, 0);
    final d = guestServerDependencies(server);
    final product = await d.catalogRepository.product('P-SKU-A');
    await d.cartRepository.add(product, product.variants.first, 2);
    await d.addressRepository.save(
      const Address(
        id: 'typed',
        recipientName: 'Khách Vãng Lai',
        phoneNumber: '0905000002',
        streetAddress: '2 Võ Nguyên Giáp',
        ward: 'Phường Sơn Trà',
        province: 'Thành phố Đà Nẵng',
        wardCode: '20194',
        provinceCode: '48',
      ),
    );
    final purchase = d.mvpPurchaseRepository!;
    final cart = await purchase.cart();
    // Order serves codes to accounts only, and says so.
    await expectLater(
      purchase.quote(
        cartRevision: cart.revision,
        addressId: (await purchase.savedAddresses()).single.id,
        voucherCode: 'welcome',
      ),
      throwsA(
        isA<ApiException>().having(
          (e) => e.failure.code,
          'code',
          'INVALID_VOUCHER_INPUT',
        ),
      ),
    );
    final body = server.requests.last.data as Map;
    expect(body['voucher_code'], 'WELCOME');
    expect(body['address'], isNotNull);
  });

  group('local quote', () {
    Future<(AppDependencies, MvpCart)> filled({bool account = true}) async {
      final d = RepositoryFactory.create(mode: DataSourceMode.mock);
      if (account) await login(d);
      await seedCart(d);
      return (d, await d.mvpPurchaseRepository!.cart());
    }

    test('the sample code lowers the delivery fee and the order', () async {
      final (d, cart) = await filled();
      final voucher = (await d.promotionsRepository.vouchers()).single;
      final quote = await d.mvpPurchaseRepository!.quote(
        cartRevision: cart.revision,
        addressId: LocalMvpPurchaseRepository.addressId,
        voucherCode: voucher.code.toLowerCase(),
      );
      expect(quote.voucherCode, voucher.code);
      // Capped by the fee itself.
      expect(quote.shippingDiscount, quote.shippingFee);
      expect(quote.merchandiseDiscount.units, BigInt.zero);
      expect(quote.total, quote.subtotal);
    });

    test('unknown codes and visitors are refused as on the server', () async {
      for (final (account, code, refusal) in [
        (true, 'NOPE', 'VOUCHER_NOT_APPLICABLE'),
        (false, 'OMAMA_FREESHIP_30K', 'INVALID_VOUCHER_INPUT'),
      ]) {
        final (d, cart) = await filled(account: account);
        await expectLater(
          d.mvpPurchaseRepository!.quote(
            cartRevision: cart.revision,
            addressId: LocalMvpPurchaseRepository.addressId,
            voucherCode: code,
          ),
          throwsA(
            isA<ApiException>().having((e) => e.failure.code, 'code', refusal),
          ),
        );
      }
    });
  });
}
