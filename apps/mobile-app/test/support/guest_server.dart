import 'dart:convert';
import 'dart:typed_data';
import 'package:dio/dio.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/features/auth/data/identity_session_store.dart';
import '../features/auth/identity_auth_repository_test.dart' show session;
import '../features/auth/identity_foundations_test.dart' show profile;

const guestAddressBody = {
  'recipient_name': 'Khách Vãng Lai',
  'phone': '0905000002',
  'street': '2 Võ Nguyên Giáp',
  'ward_code': '20194',
  'province_code': '48',
};

typedef _Order = ({
  String owner,
  String id,
  String code,
  Map<String, dynamic> quote,
});

/// Answers like the deployed Order, Catalog and Identity services. Guests hold
/// a session token that only the guest routes accept, payments need their own
/// grant, and merging a cart ends the guest session.
class GuestServer implements HttpClientAdapter {
  final requests = <RequestOptions>[];
  int sessionsIssued = 0, grantsIssued = 0;

  /// Token to session id, only while the session is live.
  final sessions = <String, String>{};
  final grants = <String, String>{};
  final carts = <String, Map<String, int>>{};
  final revisions = <String, int>{};
  final orders = <String, _Order>{};
  final mergeKeys = <String>[];
  Set<String> offSale = {};

  /// What `GET /profile/addresses` answers for the account.
  List<Map<String, dynamic>> addresses = [];

  /// Codes Promotion accepts: (kind, amount, minimum order).
  final vouchers = <String, (String, int, int)>{};

  /// Whether Order has a Promotion provider configured.
  bool vouchersEnabled = true;

  /// Whether Order can collect on delivery, and lets visitors ask for it.
  bool codEnabled = true, guestCodEnabled = true;

  /// Refuses `METHOD /path` with this status and code.
  final refusals = <String, (int, String)>{};
  String principalType = 'CUSTOMER';
  final _quotes = <String, Map<String, dynamic>>{};
  final _operations = <String, ({String owner, String orderId, int polls})>{};
  int _ids = 0;

  static const _customer = 'customer';
  String _uuid() =>
      '${(++_ids).toString().padLeft(8, '0')}-0000-4000-8000-000000000000';
  String _in(Duration duration) =>
      DateTime.now().toUtc().add(duration).toIso8601String();

  ResponseBody _json(int status, Object? body) => ResponseBody.fromString(
    jsonEncode(body),
    status,
    headers: {
      Headers.contentTypeHeader: [Headers.jsonContentType],
    },
  );
  ResponseBody _refuse(int status, String code) => _json(status, {
    'code': code,
    'message': 'The guest request could not be completed.',
    'requestId': 'r-1',
  });

  String? _bearer(RequestOptions options) =>
      (options.headers['Authorization'] as String?)?.replaceFirst(
        'Bearer ',
        '',
      );

  Map<String, dynamic> _cart(String owner) => {
    'revision': revisions[owner] ?? 0,
    'items': [
      for (final MapEntry(:key, :value) in (carts[owner] ?? {}).entries)
        {
          'item_id': key,
          'sku_code': key,
          'quantity': value,
          'unit_price': 25000,
          'product_name': 'Mè xửng $key',
        },
    ],
  };

  void _write(String owner, String sku, int quantity) {
    final cart = carts[owner] ??= {};
    quantity > 0 ? cart[sku] = quantity : cart.remove(sku);
    revisions[owner] = (revisions[owner] ?? 0) + 1;
  }

  /// Ends every guest session, as the 24-hour limit does.
  void expireSessions() => sessions.clear();

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add(options);
    final path = options.uri.path.replaceFirst('/api/v1', '');
    final route = '${options.method} $path';
    final bearer = _bearer(options);
    if (refusals[route] case (final status, final code)?) {
      return _refuse(status, code);
    }
    final body = options.data is Map
        ? Map<String, dynamic>.from(options.data as Map)
        : <String, dynamic>{};

    if (route == 'POST /guest-sessions') {
      if (bearer != null || body.isNotEmpty) {
        return _refuse(400, 'INVALID_REQUEST');
      }
      final id = _uuid(), token = 'guest-${++sessionsIssued}';
      sessions[token] = id;
      return _json(201, {
        'session_id': id,
        'access_token': token,
        'expires_at': _in(const Duration(hours: 24)),
      });
    }
    if (_public(route, options) case final reply?) {
      // Only the guest routes know a guest token.
      return bearer?.startsWith('guest-') ?? false
          ? _refuse(401, 'UNAUTHENTICATED')
          : reply;
    }

    if (RegExp(
          r'^GET /orders/([^/]+)/(payment|payment-instructions)$',
        ).firstMatch(route)
        case final match?) {
      return _payment(match[1]!, match[2]!, bearer);
    }

    final owner = bearer == session.accessToken ? _customer : sessions[bearer];
    if (owner == null) return _refuse(401, 'UNAUTHENTICATED');
    return owner == _customer
        ? _customerRoute(route, body, options)
        : _shopRoute(owner, route, body, options) ??
              _refuse(403, 'PERMISSION_DENIED');
  }

  ResponseBody? _public(String route, RequestOptions options) {
    switch (route) {
      case 'GET /public/auth/session':
        return _json(200, {
          'success': true,
          'data': {'authenticated': true},
        });
      case 'GET /users/me':
        return _json(200, {
          'success': true,
          'data': profile(type: principalType),
        });
      case 'GET /locations/checkout':
        return _json(200, {
          'provinces': [
            {
              'provinceCode': '48',
              'provinceName': 'Thành phố Đà Nẵng',
              'wards': [
                {'wardCode': '20194', 'wardName': 'Phường Sơn Trà'},
              ],
            },
          ],
        });
      case 'GET /products/search':
        final sku = options.uri.queryParameters['q'];
        return _json(200, {
          'total': 1,
          'items': [
            {
              'product_id': 'P-$sku',
              'name': 'Mè xửng $sku',
              'slug': 'me-xung',
              'base_price': {'currency_code': 'VND', 'units': 25000},
              'stock_available': 73,
            },
          ],
        });
    }
    if (RegExp(r'^GET /products/P-(.+)$').firstMatch(route) case final match?) {
      return _json(200, {
        'product_id': 'P-${match[1]}',
        'name': 'Mè xửng ${match[1]}',
        'slug': 'me-xung',
        'description': '',
        'images': <String>[],
        'variants': [
          {
            'variant_id': 'v-1',
            'sku_code': match[1],
            'name': '150 g',
            'price': {'currency_code': 'VND', 'units': 25000, 'nanos': 0},
            'stock_status': 'IN_STOCK',
            'stock_available': 73,
          },
        ],
      });
    }
    return null;
  }

  ResponseBody _customerRoute(
    String route,
    Map<String, dynamic> body,
    RequestOptions options,
  ) {
    switch (route) {
      case 'GET /customer/capabilities':
        return _json(200, {
          'actor': 'REGISTERED',
          'version': 1,
          'capabilities': [
            'CATALOG_VIEW',
            'CART_MANAGE',
            'CHECKOUT_CREATE',
            'PROFILE_MANAGE',
            'ADDRESS_MANAGE',
            'ORDER_HISTORY_VIEW',
          ],
        });
      case 'GET /profile/addresses':
        return _json(200, addresses);
      case 'POST /cart':
        final guest = sessions[body['guest_token']];
        if (guest == null) return _refuse(401, 'GUEST_SESSION_INVALID');
        final key = options.headers['Idempotency-Key'] as String;
        mergeKeys.add(key);
        final outcomes = [
          for (final MapEntry(key: sku, value: count)
              in (carts[guest] ?? {}).entries)
            if (offSale.contains(sku))
              {
                'sku_code': sku,
                'status': 'dropped',
                'requested_quantity': count,
                'quantity': 0,
                'reason': 'SKU_NOT_AVAILABLE',
              }
            else
              {
                'sku_code': sku,
                'status': 'merged',
                'requested_quantity': count + (carts[_customer]?[sku] ?? 0),
                'quantity': count + (carts[_customer]?[sku] ?? 0),
              },
        ];
        for (final item in outcomes.where((o) => o['status'] == 'merged')) {
          _write(
            _customer,
            item['sku_code']! as String,
            item['quantity']! as int,
          );
        }
        carts.remove(guest);
        sessions.remove(body['guest_token']);
        return _json(200, {
          'merge_key': key,
          'cart': _cart(_customer),
          'items': outcomes,
          'merged_at': _in(Duration.zero),
        });
      case 'GET /orders':
        return _json(200, {'items': <Object>[], 'next_cursor': ''});
    }
    return _shopRoute(_customer, route, body, options) ??
        _refuse(404, 'NOT_FOUND');
  }

  ResponseBody? _shopRoute(
    String owner,
    String route,
    Map<String, dynamic> body,
    RequestOptions options,
  ) {
    switch (route) {
      case 'GET /cart':
        return _json(200, _cart(owner));
      case 'POST /cart/items':
        if (body['revision'] != (revisions[owner] ?? 0)) {
          return _refuse(409, 'VERSION_CONFLICT');
        }
        final sku = body['sku_code'] as String;
        _write(
          owner,
          sku,
          (carts[owner]?[sku] ?? 0) + (body['quantity'] as int),
        );
        return _json(200, _cart(owner));
      case 'POST /checkout/quote':
        // The order of these checks is the one Order uses.
        final code = body['voucher_code'];
        final cod = body['payment_method'] == 'COD';
        if (cod && owner != _customer && !guestCodEnabled) {
          return _refuse(403, 'GUEST_CHECKOUT_DISABLED');
        }
        if (code != null && !vouchersEnabled) {
          return _refuse(422, 'VOUCHER_FEATURE_DISABLED');
        }
        if (code != null && (owner != _customer || cod)) {
          return _refuse(422, 'INVALID_VOUCHER_INPUT');
        }
        final savedId = body['shipping_address_id'];
        if ((body['address'] == null) == (savedId == null)) {
          return _refuse(422, 'ADDRESS_REQUIRED');
        }
        final saved = addresses.where((a) => a['id'] == savedId).firstOrNull;
        final address =
            body['address'] ??
            {
              'recipient_name': saved!['recipient_name'],
              'phone': saved['phone_number'],
              'street': saved['street_address'],
              'ward_code': saved['ward_code'],
              'province_code': saved['province_code'],
            };
        if (body['cart_revision'] != (revisions[owner] ?? 0)) {
          return _refuse(409, 'VERSION_CONFLICT');
        }
        if (cod && !codEnabled) return _refuse(422, 'COD_NOT_AVAILABLE');
        final id = _uuid(), items = _cart(owner)['items'] as List;
        final subtotal = items.fold<int>(
          0,
          (sum, i) => sum + 25000 * ((i as Map)['quantity'] as int),
        );
        final voucher = vouchers[code];
        if (code != null && (voucher == null || subtotal < voucher.$3)) {
          return _refuse(422, 'VOUCHER_NOT_APPLICABLE');
        }
        final amount = voucher?.$2 ?? 0;
        final freeShipping = voucher?.$1 == 'FREE_SHIPPING';
        final expiry = _in(const Duration(minutes: 5));
        return _json(
          200,
          _quotes[id] = {
            'quote_id': id,
            'cart_revision': body['cart_revision'],
            'payment_method': body['payment_method'],
            'items': items,
            'address': address,
            'catalog_snapshot_id': 'snapshot',
            'shipping_quote_reference': 'shipping',
            'subtotal': subtotal,
            'shipping_fee': 15000,
            'voucher_code': ?code,
            'merchandise_discount': freeShipping ? 0 : amount,
            'shipping_discount': freeShipping ? amount : 0,
            'final_amount': subtotal + 15000 - amount,
            'expires_at': expiry,
            'catalog_expires_at': expiry,
            'shipping_expires_at': expiry,
          },
        );
      case 'POST /checkout':
        final quote = _quotes[body['quote_id']];
        if (quote == null) return _refuse(404, 'QUOTE_NOT_FOUND');
        if (body['payment_method'] != quote['payment_method']) {
          return _refuse(409, 'QUOTE_MISMATCH');
        }
        final id = _uuid(), order = _uuid();
        _operations[id] = (owner: owner, orderId: order, polls: 0);
        orders[order] = (
          owner: owner,
          id: order,
          code: 'GH-${orders.length + 1}',
          quote: quote,
        );
        return _json(202, _operation(id));
    }
    if (RegExp(r'^(PUT|DELETE) /cart/items/(.+)$').firstMatch(route)
        case final match?) {
      _write(owner, match[2]!, match[1] == 'PUT' ? body['quantity'] as int : 0);
      return match[1] == 'PUT'
          ? _json(200, _cart(owner))
          : ResponseBody.fromString('', 204);
    }
    if (RegExp(r'^GET /checkout-operations/(.+)$').firstMatch(route)
        case final match?) {
      final record = _operations[match[1]];
      if (record == null || record.owner != owner) {
        return _refuse(404, 'NOT_FOUND');
      }
      _operations[match[1]!] = (
        owner: owner,
        orderId: record.orderId,
        polls: record.polls + 1,
      );
      carts.remove(owner);
      revisions[owner] = (revisions[owner] ?? 0) + 1;
      return _json(200, _operation(match[1]!));
    }
    if (RegExp(r'^GET /orders/([^/]+)$').firstMatch(route) case final match?) {
      final order = orders[match[1]];
      return order == null || order.owner != owner
          ? _refuse(404, 'ORDER_NOT_FOUND')
          : _json(200, _order(order));
    }
    if (RegExp(r'^POST /orders/([^/]+)/guest-payment-access$').firstMatch(route)
        case final match? when owner != _customer) {
      final key = options.headers['Idempotency-Key'];
      if (key is! String || !RegExp(r'^[!-~]{16,128}$').hasMatch(key)) {
        return _refuse(400, 'INVALID_IDEMPOTENCY_KEY');
      }
      if (orders[match[1]]?.owner != owner) {
        return _refuse(404, 'ORDER_NOT_FOUND');
      }
      final token = 'grant-${++grantsIssued}';
      grants
        ..removeWhere((_, order) => order == match[1])
        ..[token] = match[1]!;
      return _json(201, {
        'access_token': token,
        'token_type': 'Bearer',
        'order_id': match[1],
        'expires_at': _in(const Duration(minutes: 10)),
        'session_expires_at': _in(const Duration(hours: 24)),
        'grant_version': grantsIssued,
      });
    }
    return null;
  }

  final _accepted = DateTime.now().toUtc();
  Map<String, dynamic> _operation(String id) {
    final record = _operations[id]!, done = record.polls > 0;
    return {
      'operation_id': id,
      'status': done ? 'SUCCEEDED' : 'ACCEPTED',
      'stage': done ? 'DONE' : 'VALIDATING',
      'order_id': done ? record.orderId : null,
      'accepted_at': _accepted.toIso8601String(),
      'updated_at': _accepted
          .add(Duration(seconds: record.polls))
          .toIso8601String(),
    };
  }

  bool _cod(_Order order) => order.quote['payment_method'] == 'COD';
  Map<String, dynamic> _order(_Order order) => {
    'order_id': order.id,
    'operation_id': order.id,
    'order_code': order.code,
    'status': _cod(order) ? 'CONFIRMED_COD' : 'PENDING_PAYMENT',
    'payment_status': 'UNPAID',
    'payment_method': order.quote['payment_method'],
    'subtotal': order.quote['subtotal'],
    'shipping_fee': order.quote['shipping_fee'],
    'final_amount': order.quote['final_amount'],
    'version': 1,
    'operational_hold': false,
    'cancellation_status': 'NONE',
    'compensation_status': 'NOT_REQUIRED',
    // Order offers cancelling to every owner, though it refuses guests.
    'allowed_actions': [
      'CONTACT_SUPPORT',
      if (!_cod(order)) ...['PAY', 'CANCEL'],
    ],
    'created_at': _accepted.toIso8601String(),
    'updated_at': _accepted.toIso8601String(),
    'snapshot': order.quote,
  };

  late final _payableUntil = _in(const Duration(minutes: 10));
  ResponseBody _payment(String id, String kind, String? bearer) {
    final order = orders[id];
    final allowed =
        order != null &&
        (order.owner == _customer
            ? bearer == session.accessToken
            : grants[bearer] == id);
    if (!allowed) return _refuse(401, 'UNAUTHENTICATED');
    final shared = {
      'order_id': id,
      'intent_id': '99999999-0000-4000-8000-000000000000',
      'provider': 'SEPAY',
      'method': 'VIETQR',
      'currency': 'VND',
      'can_pay': true,
      'version': 1,
      'expires_at': _payableUntil,
      'server_time': _in(Duration.zero),
    };
    return _json(200, {
      ...shared,
      if (kind == 'payment') ...{
        'order_status': 'PENDING_PAYMENT',
        'payment_status': 'UNPAID',
        'display_state': 'WAITING_PAYMENT',
        'intent_status': 'ACTIVE',
        'expected_amount': order.quote['final_amount'],
        'allocated_amount': 0,
        'refunded_amount': 0,
        'has_open_reconciliation': false,
        'next_poll_after_seconds': 0,
      } else ...{
        'amount': order.quote['final_amount'],
        'payment_code': 'OMPABCDEFGHIJKL',
        'receiver': {
          'bank_code': 'FIXTURE',
          'bank_name': 'Fixture bank',
          'account_number': '001234',
          'account_holder': 'LOCAL FIXTURE',
          'mode': 'BANK_ACCOUNT',
        },
        'transfer_content': 'OMPABCDEFGHIJKL',
        'qr_url': 'https://example.invalid/fixture-qr.png',
      },
    });
  }

  @override
  void close({bool force = false}) {}
}

/// The app wired as in backend mode, talking to [server]. With [signedIn] the
/// device holds an account session, opened by `authRepository.restoreSession`.
AppDependencies guestServerDependencies(
  GuestServer server, {
  bool signedIn = false,
}) {
  final store = MemoryIdentitySessionStore();
  if (signedIn) store.write(session);
  return RepositoryFactory.create(
    mode: DataSourceMode.backend,
    apiBaseUrl: 'https://live.test',
    identityAuth: true,
    identityBaseUrl: 'https://live.test/api/v1',
    identityAuthorizationOrigins: {'https://sso.invalid'},
    identityStore: store,
    httpClientAdapter: server,
  );
}
