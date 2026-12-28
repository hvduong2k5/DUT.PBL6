import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_models.dart';
import '../../support/guest_server.dart';

const _typed = Address(
  id: 'typed',
  recipientName: 'Khách Vãng Lai',
  phoneNumber: '0905000002',
  streetAddress: '2 Võ Nguyên Giáp',
  ward: 'Phường Sơn Trà',
  province: 'Thành phố Đà Nẵng',
  wardCode: '20194',
  provinceCode: '48',
);

Future<void> _add(AppDependencies d, String sku, [int quantity = 1]) async {
  final Product product = await d.catalogRepository.product('P-$sku');
  await d.cartRepository.add(product, product.variants.first, quantity);
}

/// Orders the whole guest cart and returns the order id.
Future<String> _order(AppDependencies d) async {
  await d.addressRepository.save(_typed);
  final purchase = d.mvpPurchaseRepository!;
  final cart = await purchase.cart();
  final address = (await purchase.savedAddresses()).single;
  final quote = await purchase.quote(
    cartRevision: cart.revision,
    addressId: address.id,
  );
  final checkout = d.mvpCheckoutRuntime!.repository;
  final accepted = await checkout.accept(
    MvpCheckoutInput.fromQuote(quote),
    key: 'synthetic-checkout-key',
  );
  return (await checkout.operation(accepted.id)).orderId!;
}

Matcher _refused(FailureKind kind) => throwsA(
  isA<ApiException>().having((error) => error.failure.kind, 'kind', kind),
);

void main() {
  late GuestServer server;
  setUp(() => server = GuestServer());
  Iterable<String> sent(String route) => server.requests
      .map((r) => '${r.method} ${r.uri.path.replaceFirst('/api/v1', '')}')
      .where((r) => r == route);

  group('guest cart', () {
    test('looking at an empty cart opens no session', () async {
      final cart = await guestServerDependencies(
        server,
      ).cartRepository.getCart();
      expect(cart.items, isEmpty);
      expect(server.sessionsIssued, 0);
    });

    test('the first line opens one session that later runs reuse', () async {
      final first = guestServerDependencies(server);
      await _add(first, 'SKU-A');
      await _add(first, 'SKU-A', 2);
      final restarted = guestServerDependencies(server);
      final cart = await restarted.cartRepository.getCart();
      expect(cart.items.single.quantity, 3);
      expect(cart.items.single.variant.stock, 73);
      expect(server.sessionsIssued, 1);
    });

    test('lines can be changed and removed', () async {
      final d = guestServerDependencies(server);
      await _add(d, 'SKU-A');
      await _add(d, 'SKU-B');
      expect(
        (await d.cartRepository.update('SKU-A', 4)).items.first.quantity,
        4,
      );
      expect(
        (await d.cartRepository.remove('SKU-A')).items.single.variant.sku,
        'SKU-B',
      );
      expect((await d.cartRepository.clear()).items, isEmpty);
    });

    test(
      'an ended session reads as empty and the next line renews it',
      () async {
        final d = guestServerDependencies(server);
        await _add(d, 'SKU-A');
        server.expireSessions();
        await _add(d, 'SKU-B');
        expect(server.sessionsIssued, 2);
        expect(
          (await d.cartRepository.getCart()).items.single.variant.sku,
          'SKU-B',
        );
        server.expireSessions();
        expect((await d.cartRepository.getCart()).items, isEmpty);
      },
    );

    test('a refused session keeps the reason of the service', () async {
      server.refusals['POST /guest-sessions'] = (429, 'GUEST_RATE_LIMITED');
      await expectLater(
        _add(guestServerDependencies(server), 'SKU-A'),
        throwsA(
          isA<ApiException>().having(
            (error) => error.failure.message,
            'message',
            contains('phiên mua hàng'),
          ),
        ),
      );
    });
  });

  group('guest order', () {
    test(
      'a typed address is quoted, ordered and paid without sign-in',
      () async {
        final d = guestServerDependencies(server);
        await _add(d, 'SKU-A', 2);
        final id = await _order(d);
        final quoted = server.requests.singleWhere(
          (r) => r.uri.path.endsWith('/checkout/quote'),
        );
        expect((quoted.data as Map)['address'], guestAddressBody);

        final orders = d.mvpOrdersRuntime!.repository;
        final order = await orders.order(id);
        expect(order.canPay, isTrue);
        final payment = await orders.payment(id);
        final instructions = await orders.instructions(id);
        expect(payment.expected, order.total);
        expect(instructions.transferContent, 'OMPABCDEFGHIJKL');
        // One grant serves every read of the order.
        expect(server.grantsIssued, 1);
      },
    );

    test('a payment grant that ended is replaced', () async {
      final d = guestServerDependencies(server);
      await _add(d, 'SKU-A');
      final id = await _order(d), orders = d.mvpOrdersRuntime!.repository;
      await orders.payment(id);
      server.grants.clear();
      expect((await orders.payment(id)).orderId, id);
      expect(server.grantsIssued, 2);
    });

    test('cancelling is not offered, as Order refuses it to guests', () async {
      final d = guestServerDependencies(server);
      await _add(d, 'SKU-A');
      final id = await _order(d);
      final order = await d.mvpOrdersRuntime!.repository.order(id);
      expect(order.actions, isNot(contains('CANCEL')));
      expect(order.actions, contains('PAY'));
    });

    test('the order opens after a restart until the session ends', () async {
      final d = guestServerDependencies(server);
      await _add(d, 'SKU-A');
      final id = await _order(d);
      final later = guestServerDependencies(server).mvpOrdersRuntime!;
      expect((await later.repository.order(id)).id, id);
      server.expireSessions();
      await expectLater(
        later.repository.order(id),
        throwsA(
          isA<ApiException>().having(
            (error) => error.failure.code,
            'code',
            'GUEST_SESSION_EXPIRED',
          ),
        ),
      );
    });

    test('the order code is kept even if the order was never opened', () async {
      final d = guestServerDependencies(server);
      await _add(d, 'SKU-A');
      await _order(d);
      await pumpEventQueue();
      final book = guestServerDependencies(server).guestPurchase!.orders;
      await book.load();
      expect(book.orders.single.code, 'GH-1');
      expect(book.orders.single.total, isNotNull);
    });

    test('orders of an account still need sign-in', () async {
      final orders = guestServerDependencies(
        server,
      ).mvpOrdersRuntime!.repository;
      await expectLater(
        () async => orders.firstPage(),
        _refused(FailureKind.unauthenticated),
      );
      await expectLater(
        () async => orders.order('12345678-0000-4000-8000-000000000000'),
        _refused(FailureKind.unauthenticated),
      );
      expect(server.requests, isEmpty);
    });
  });

  group('sign-in', () {
    Future<AppDependencies> signIn() async {
      final d = guestServerDependencies(server, signedIn: true);
      expect(await d.authRepository.restoreSession(), isNotNull);
      return d;
    }

    test('moves the guest cart into the account once', () async {
      await _add(guestServerDependencies(server), 'SKU-A', 2);
      server.carts['customer'] = {'SKU-A': 1, 'SKU-B': 1};
      final d = await signIn();
      final cart = await d.cartRepository.getCart();
      expect(
        {for (final line in cart.items) line.variant.sku: line.quantity},
        {'SKU-A': 3, 'SKU-B': 1},
      );
      expect(cart.merge, isNull);
      await d.cartRepository.getCart();
      expect(sent('POST /cart'), hasLength(1));
      expect(server.mergeKeys.single, matches(RegExp(r'^[0-9a-f]{64}$')));
    });

    test('names what the account cart could not take', () async {
      final guest = guestServerDependencies(server);
      await _add(guest, 'SKU-A');
      await _add(guest, 'SKU-B');
      server.offSale = {'SKU-A'};
      final cart = await (await signIn()).cartRepository.getCart();
      expect(cart.items.single.variant.sku, 'SKU-B');
      expect(cart.merge!.message, contains('1 sản phẩm'));
      expect(cart.merge!.retry, isFalse);
    });

    test('keeps the guest cart when merging fails, then retries', () async {
      await _add(guestServerDependencies(server), 'SKU-A');
      final d = await signIn();
      server.refusals['POST /cart'] = (503, 'CART_MERGE_UNAVAILABLE');
      final failed = await d.cartRepository.getCart();
      expect(failed.items, isEmpty);
      expect(failed.merge!.retry, isTrue);
      server.refusals.clear();
      final cart = await d.cartRepository.getCart();
      expect(cart.items.single.variant.sku, 'SKU-A');
      expect(cart.merge, isNull);
    });

    test('leaves the session alone when its cart is empty', () async {
      // Merging ends the session, and with it access to the order.
      final guest = guestServerDependencies(server);
      await _add(guest, 'SKU-A');
      final id = await _order(guest);
      final d = await signIn();
      await d.cartRepository.getCart();
      expect(sent('POST /cart'), isEmpty);
      final orders = d.mvpOrdersRuntime!.repository;
      expect((await orders.order(id)).id, id);
      expect((await orders.payment(id)).orderId, id);
    });

    test('an employee account never takes the guest cart', () async {
      await _add(guestServerDependencies(server), 'SKU-A');
      server.principalType = 'EMPLOYEE';
      await (await signIn()).cartRepository.getCart();
      expect(sent('POST /cart'), isEmpty);
      expect(server.sessions, hasLength(1));
    });
  });
}
