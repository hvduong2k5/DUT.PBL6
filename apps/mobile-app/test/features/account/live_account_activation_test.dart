import 'dart:convert';
import 'dart:typed_data';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/features/account/data/rest_customer_account_repository.dart';
import 'package:mobile_app/features/account/presentation/profile_cubit.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/auth/data/customer_capabilities_repositories.dart';
import 'package:mobile_app/features/auth/domain/auth_models.dart';
import 'package:mobile_app/features/auth/domain/auth_repository.dart';
import 'package:mobile_app/features/auth/domain/identity_persona.dart';
import 'package:mobile_app/features/cart/data/mvp_cart_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';
import '../auth/identity_foundations_test.dart' as identity;

class _Auth extends Mock implements AuthRepository {}

/// Answers like the deployed Profile, Order and Catalog services: field names,
/// status codes and English error sentences are copied from their handlers.
class LiveServer implements HttpClientAdapter {
  LiveServer({this.status = 'PENDING_VERIFICATION', this.phone = ''});
  String status, phone, name = 'an@example.com';
  int version = 1;
  bool signedIn = true;
  Set<String> removedSkus = {};

  /// SKU to stock, in the order the product lists its variants.
  Map<String, int?> stock = {'OM-MX-01': 73};
  int cartQuantity = 2;
  Map<String, dynamic>? added;
  final requests = <RequestOptions>[];

  Map<String, dynamic> get profile => {
    'id': '0b0f3a52-3f5e-4c43-9d50-0d6c1c1f0a01',
    'user_id': '0b0f3a52-3f5e-4c43-9d50-0d6c1c1f0a02',
    'full_name': name,
    'phone_number': phone,
    'email': 'an@example.com',
    'gender': 'UNSPECIFIED',
    'avatar_url': '',
    'preferences': {'dietary_preference': 'NORMAL'},
    'status': status,
    'version': version,
    'created_at': '2026-12-01T08:00:00Z',
    'updated_at': '2026-12-01T08:00:00Z',
  };

  ResponseBody _json(int code, Object body) => ResponseBody.fromString(
    jsonEncode(body),
    code,
    headers: {
      Headers.contentTypeHeader: [Headers.jsonContentType],
    },
  );

  ResponseBody _orderError(int code, String error) => _json(code, {
    'code': error,
    'message': 'The guest request could not be completed.',
    'requestId': 'r-1',
  });

  /// The Order service checks the session, then the account status.
  ResponseBody? _refusal() => !signedIn
      ? _orderError(401, 'UNAUTHENTICATED')
      : status != 'ACTIVE'
      ? _orderError(403, 'CUSTOMER_VERIFICATION_REQUIRED')
      : null;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add(options);
    switch ('${options.method} ${options.path}') {
      case 'GET /api/v1/profile':
        return _json(200, profile);
      case 'PUT /api/v1/profile':
        if (options.headers['If-Match'] != '"$version"') {
          return _json(409, {
            'code': 'VERSION_CONFLICT',
            'error': 'refresh the resource and retry',
          });
        }
        final body = options.data as Map;
        if ((body['full_name'] as String).length > 150) {
          const message = 'must be non-empty and within the maximum length';
          return _json(400, {
            'code': 'VALIDATION_ERROR',
            'error': message,
            'errors': [
              {'field': 'full_name', 'message': message},
            ],
          });
        }
        name = body['full_name'] as String;
        phone = '+84${(body['phone_number'] as String).substring(1)}';
        status = 'ACTIVE';
        version++;
        return _json(200, profile);
      case 'GET /api/v1/customer/capabilities':
        return _json(200, {
          'actor': 'REGISTERED',
          'version': 1,
          'capabilities': status == 'ACTIVE'
              ? [
                  'CATALOG_VIEW',
                  'CART_MANAGE',
                  'CHECKOUT_CREATE',
                  'PROFILE_MANAGE',
                  'ADDRESS_MANAGE',
                  'ORDER_HISTORY_VIEW',
                  'SUPPORT_CREATE',
                  'LOYALTY_VIEW',
                ]
              : ['PROFILE_MANAGE'],
        });
      case 'GET /api/v1/cart':
        if (_refusal() case final refusal?) return refusal;
        return _json(200, {
          'revision': 3,
          'items': [
            {
              'item_id': 'line-1',
              'sku_code': 'OM-MX-01',
              'quantity': cartQuantity,
              'unit_price': 25000,
              'product_name': 'Mè xửng giòn · 150 g',
            },
          ],
        });
      case 'POST /api/v1/cart/items':
        if (_refusal() case final refusal?) return refusal;
        added = Map<String, dynamic>.from(options.data as Map);
        return _json(200, {
          'revision': 4,
          'items': [
            {
              'item_id': 'line-1',
              'sku_code': 'OM-MX-01',
              'quantity': added!['quantity'],
              'product_name': 'Mè xửng giòn · 150 g',
            },
          ],
        });
      case 'PUT /api/v1/cart/items/line-1':
        if (_refusal() case final refusal?) return refusal;
        cartQuantity = (options.data as Map)['quantity'] as int;
        return _json(200, {
          'revision': 4,
          'items': [
            {
              'item_id': 'line-1',
              'sku_code': 'OM-MX-01',
              'quantity': cartQuantity,
              'product_name': 'Mè xửng giòn · 150 g',
            },
          ],
        });
      case 'GET /api/v1/products/search':
        final found =
            stock.containsKey(options.queryParameters['q']) &&
            !removedSkus.contains(options.queryParameters['q']);
        return _json(200, {
          'total': found ? 1 : 0,
          'items': [
            if (found)
              {
                'product_id': 'P-1',
                'name': 'Mè xửng giòn · 150 g',
                'slug': 'me-xung-gion',
                'base_price': {
                  'currency_code': 'VND',
                  'units': 25000,
                  'nanos': 0,
                },
                'stock_available': stock.values.first,
              },
          ],
        });
      case 'GET /api/v1/products/P-1':
        return _json(200, {
          'product_id': 'P-1',
          'name': 'Mè xửng giòn · 150 g',
          'slug': 'me-xung-gion',
          'description': 'Mô tả',
          'images': ['https://img.test/me-xung.webp'],
          'variants': [
            for (final (index, MapEntry(:key, :value)) in stock.entries.indexed)
              {
                'variant_id': 'v-$index',
                'sku_code': key,
                'name': 'Gói ${index + 1}',
                'price': {
                  'currency_code': 'VND',
                  'units': 25000 * (index + 1),
                  'nanos': 0,
                },
                'stock_status': 'UNKNOWN',
                'stock_available': value,
              },
          ],
        });
      case 'GET /api/v1/products/variants/OM-MX-01':
        if (removedSkus.contains('OM-MX-01')) {
          return _json(404, {'error_code': 'ERR_CATALOG_VARIANT_NOT_FOUND'});
        }
        return _json(200, {
          'variant': {
            'variant_id': 'v-1',
            'sku_code': 'OM-MX-01',
            'name': '150g',
            'price': {'currency_code': 'VND', 'units': 25000, 'nanos': 0},
            'stock_status': 'UNKNOWN',
            'stock_available': null,
          },
        });
    }
    return _json(404, {'code': 'NOT_FOUND'});
  }

  @override
  void close({bool force = false}) {}
}

ApiClient clientOf(LiveServer server) => ApiClient(
  dio: Dio(BaseOptions(baseUrl: 'https://live.test'))
    ..httpClientAdapter = server,
  manageCookies: false,
  accessTokenReader: () async => 'synthetic-fixture',
);

AppDependencies liveDependencies(
  LiveServer server, {
  CatalogRepository? catalog,
  AiChatRepository? chat,
}) {
  final auth = _Auth(), client = clientOf(server);
  final user = AuthUser(
    id: 'principal-1',
    phoneNumber: '',
    fullName: 'An',
    persona: IdentityPersona.fromJson(identity.profile()),
  );
  when(
    auth.restoreSession,
  ).thenAnswer((_) async => server.signedIn ? user : null);
  final d = RepositoryFactory.create(mode: DataSourceMode.mock);
  return AppDependencies(
    catalogRepository: catalog ?? d.catalogRepository,
    cartRepository: MvpCartRepository(client),
    checkoutRepository: d.checkoutRepository,
    ordersRepository: d.ordersRepository,
    addressRepository: d.addressRepository,
    authRepository: auth,
    notificationsRepository: d.notificationsRepository,
    promotionsRepository: d.promotionsRepository,
    customerAccountRepository: RestCustomerAccountRepository(client),
    guestOrdersRepository: d.guestOrdersRepository,
    supportRepository: d.supportRepository,
    capabilitiesRepository: RestCustomerCapabilitiesRepository(client),
    traceRepository: d.traceRepository,
    returnsRepository: d.returnsRepository,
    b2bRepository: d.b2bRepository,
    reviewsRepository: d.reviewsRepository,
    recommendationsRepository: d.recommendationsRepository,
    aiChatRepository: chat ?? d.aiChatRepository,
    articlesRepository: d.articlesRepository,
  );
}

Finder _field(String label) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.labelText == label,
);

Future<void> _open(
  WidgetTester tester,
  LiveServer server,
  String location,
) async {
  tester.view.physicalSize = const Size(393, 852);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    OmaApp(initialLocation: location, dependencies: liveDependencies(server)),
  );
  await tester.pumpAndSettle();
  // Lets the delayed sample recommendations finish before the test ends.
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('reads the profile as the Profile service sends it', () async {
    final server = LiveServer(status: 'ACTIVE', phone: '+84905123456');
    final profile = await RestCustomerAccountRepository(
      clientOf(server),
    ).profile();
    expect(profile.user.fullName, 'an@example.com');
    expect(profile.user.phoneNumber, '+84905123456');
    expect(profile.version, 1);
    expect(profile.pendingVerification, isFalse);
  });

  test('saving sends the phone and version, never a changed email', () async {
    final server = LiveServer();
    final cubit = ProfileCubit(RestCustomerAccountRepository(clientOf(server)));
    await cubit.load();
    expect(cubit.state.profile!.pendingVerification, isTrue);

    await cubit.save('An Nguyễn', 'an@example.com', phone: '12345');
    expect(cubit.state.errors.keys, ['phone_number']);
    expect(server.requests.where((r) => r.method == 'PUT'), isEmpty);

    await cubit.save('An Nguyễn', 'an@example.com', phone: '0905 123 456');
    final put = server.requests.singleWhere((r) => r.method == 'PUT');
    expect(put.data, {'full_name': 'An Nguyễn', 'phone_number': '0905123456'});
    expect(put.headers['If-Match'], '"1"');
    expect(cubit.state.activated, isTrue);

    await cubit.save('An Nguyễn', 'an@example.com', phone: '+84905123456');
    expect(cubit.state.saved, isTrue);
    expect(cubit.state.activated, isFalse);
    await cubit.close();
  });

  test('explains rejected fields and stale versions in Vietnamese', () async {
    final server = LiveServer();
    final cubit = ProfileCubit(RestCustomerAccountRepository(clientOf(server)));
    await cubit.load();
    await cubit.save('A' * 151, '', phone: '0905123456');
    expect(cubit.state.errors['full_name'], contains('150 ký tự'));
    server.version = 5;
    await cubit.save('An', '', phone: '0905123456');
    expect(cubit.state.conflict, isTrue);
    expect(cubit.state.message, 'Dữ liệu đã thay đổi. Vui lòng tải lại.');
    await cubit.close();
  });

  testWidgets('a new account activates from the cart and can then buy', (
    tester,
  ) async {
    final server = LiveServer();
    await _open(tester, server, '/cart');
    expect(find.text('Hoàn thiện hồ sơ để mua hàng'), findsOneWidget);

    await tester.tap(find.text('Đến hồ sơ cá nhân'));
    await tester.pumpAndSettle();
    expect(find.textContaining('chờ kích hoạt'), findsOneWidget);
    expect(_field('Email liên hệ'), findsNothing);
    await tester.enterText(_field('Số điện thoại tài khoản'), '0905123456');
    await tester.ensureVisible(find.text('Lưu thay đổi'));
    await tester.tap(find.text('Lưu thay đổi'));
    await tester.pumpAndSettle();
    expect(find.textContaining('đã được kích hoạt'), findsOneWidget);

    await tester.tap(find.byTooltip('Quay lại'));
    await tester.pumpAndSettle();
    expect(find.text('Mè xửng giòn · 150 g'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('unknown stock does not make a cart line unavailable', (
    tester,
  ) async {
    await _open(
      tester,
      LiveServer(status: 'ACTIVE', phone: '+84905123456')
        ..stock = {'OM-MX-01': null},
      '/cart',
    );
    expect(find.text('Mè xửng giòn · 150 g'), findsOneWidget);
    expect(find.text('Quy cách hiện không khả dụng.'), findsNothing);
    expect(find.textContaining('Còn '), findsNothing);
  });

  testWidgets('a product taken off sale does not hide the whole cart', (
    tester,
  ) async {
    final server = LiveServer(status: 'ACTIVE', phone: '+84905123456')
      ..removedSkus = {'OM-MX-01'};
    await _open(tester, server, '/cart');
    expect(find.text('Mè xửng giòn · 150 g'), findsOneWidget);
    expect(find.text('Quy cách hiện không khả dụng.'), findsOneWidget);
    expect(find.byIcon(Icons.delete_outline), findsWidgets);
  });

  testWidgets('a signed-out visitor is asked to sign in, not shown an error', (
    tester,
  ) async {
    await _open(tester, LiveServer()..signedIn = false, '/cart');
    expect(find.text('Đăng nhập để xem giỏ hàng'), findsOneWidget);
    expect(find.text('Đã xảy ra lỗi'), findsNothing);
  });

  testWidgets('pages closed to a pending account explain how to open them', (
    tester,
  ) async {
    await _open(tester, LiveServer(), AppRoutes.addresses);
    expect(find.text('Hoàn thiện hồ sơ để mua hàng'), findsOneWidget);
    expect(find.text('Đến hồ sơ cá nhân'), findsOneWidget);
  });
}
