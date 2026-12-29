import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:mobile_app/core/config/app_config.dart';
import 'package:mobile_app/features/account/data/guest_address_repository.dart';
import 'package:mobile_app/features/auth/data/guest_session.dart';
import 'package:mobile_app/features/cart/data/guest_cart_repository.dart';
import 'package:mobile_app/features/checkout/data/guest_mvp_checkout_repositories.dart';
import 'package:mobile_app/features/orders/data/guest_mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/domain/guest_order_book.dart';
import 'package:mobile_app/features/cart/data/mvp_cart_repository.dart';
import 'package:mobile_app/features/account/data/profile_address_repository.dart';
import 'package:mobile_app/features/auth/data/identity_mvp_guards.dart';
import 'package:mobile_app/features/checkout/data/rest_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/data/rest_mvp_checkout_repository.dart';
import 'package:mobile_app/features/orders/data/rest_mvp_orders_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/data/local_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_repository.dart';
import 'package:mobile_app/features/checkout/data/local_mvp_checkout_repository.dart';
import 'package:mobile_app/features/checkout/data/mvp_checkout_store.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/data/local_mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/data/mvp_cancellation_store.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/guest_fallback.dart';
import 'package:mobile_app/core/storage/token_store.dart';
import 'package:mobile_app/features/account/data/in_memory_address_repository.dart';
import 'package:mobile_app/features/account/data/rest_address_repository.dart';
import 'package:mobile_app/features/account/domain/address_repository.dart';
import 'package:mobile_app/features/auth/data/mock_auth_repository.dart';
import 'package:mobile_app/features/auth/data/local_auth_repository.dart';
import 'package:mobile_app/features/auth/data/local_password_hasher.dart';
import 'package:mobile_app/features/auth/data/rest_auth_repository.dart';
import 'package:mobile_app/features/auth/data/identity_auth_repository.dart';
import 'package:mobile_app/features/auth/data/identity_api.dart';
import 'package:mobile_app/features/auth/data/identity_session_store.dart';
import 'package:mobile_app/features/auth/data/native_identity_browser.dart';
import 'package:mobile_app/features/auth/data/identity_purchase_guards.dart';
import 'package:mobile_app/features/auth/domain/auth_repository.dart';
import 'package:mobile_app/features/cart/data/in_memory_cart_repository.dart';
import 'package:mobile_app/features/cart/data/rest_cart_repository.dart';
import 'package:mobile_app/features/cart/domain/cart_repository.dart';
import 'package:mobile_app/features/catalog/data/mock_catalog_repository.dart';
import 'package:mobile_app/features/catalog/data/rest_catalog_remote_data_source.dart';
import 'package:mobile_app/features/catalog/data/rest_catalog_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';
import 'package:mobile_app/features/checkout/data/mock_checkout_repository.dart';
import 'package:mobile_app/features/checkout/data/rest_checkout_repository.dart';
import 'package:mobile_app/features/checkout/domain/checkout_repository.dart';
import 'package:mobile_app/features/notifications/data/local_notifications_repository.dart';
import 'package:mobile_app/features/notifications/domain/app_notification.dart';
import 'package:mobile_app/features/orders/data/mock_orders_repository.dart';
import 'package:mobile_app/features/orders/data/rest_orders_repository.dart';
import 'package:mobile_app/features/orders/domain/orders_repository.dart';
import 'package:mobile_app/features/promotions/domain/promotions_repository.dart';
import 'package:mobile_app/features/promotions/data/mock_promotions_repository.dart';
import 'package:mobile_app/features/promotions/data/rest_promotions_repository.dart';
import 'package:mobile_app/features/account/domain/customer_account_repository.dart';
import 'package:mobile_app/features/account/data/mock_customer_account_repository.dart';
import 'package:mobile_app/features/account/data/rest_customer_account_repository.dart';
import 'package:mobile_app/features/orders/domain/guest_orders_repository.dart';
import 'package:mobile_app/features/orders/data/mock_guest_orders_repository.dart';
import 'package:mobile_app/features/orders/data/rest_guest_orders_repository.dart';
import 'package:mobile_app/features/support/domain/support_repository.dart';
import 'package:mobile_app/features/support/data/rest_support_repository.dart';
import 'package:mobile_app/features/support/data/mock_support_repository.dart';
import 'package:mobile_app/features/auth/domain/customer_capabilities.dart';
import 'package:mobile_app/features/auth/data/customer_capabilities_repositories.dart';
import 'package:mobile_app/features/trace/domain/trace_repository.dart';
import 'package:mobile_app/features/trace/data/trace_repositories.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/data/rest_returns_repository.dart';
import 'package:mobile_app/features/returns/data/return_intake_store.dart';
import 'package:mobile_app/features/returns/data/mock_returns_repository.dart';
import 'package:mobile_app/features/b2b/domain/b2b_repository.dart';
import 'package:mobile_app/features/b2b/data/rest_b2b_repository.dart';
import 'package:mobile_app/features/b2b/data/mock_b2b_repository.dart';
import 'package:mobile_app/features/reviews/domain/reviews_repository.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';
import 'package:mobile_app/features/recommendations/data/recommendations_repositories.dart';
import 'package:mobile_app/features/reviews/data/rest_reviews_repository.dart';
import 'package:mobile_app/features/reviews/data/mock_reviews_repository.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/data/mock_articles_repository.dart';
import 'package:mobile_app/features/articles/data/rest_articles_repository.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/data/ai_conversation_store.dart';
import 'package:mobile_app/features/assistant/data/rest_ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/data/mock_ai_chat_repository.dart';

class AppDependencies {
  const AppDependencies({
    this.mvpPurchaseRepository,
    this.mvpCheckoutRuntime,
    this.mvpOrdersRuntime,
    this.guestPurchase,
    required this.catalogRepository,
    required this.cartRepository,
    required this.checkoutRepository,
    required this.ordersRepository,
    required this.addressRepository,
    required this.authRepository,
    required this.notificationsRepository,
    required this.promotionsRepository,
    required this.customerAccountRepository,
    required this.guestOrdersRepository,
    required this.supportRepository,
    required this.capabilitiesRepository,
    required this.traceRepository,
    required this.returnsRepository,
    required this.b2bRepository,
    required this.reviewsRepository,
    required this.recommendationsRepository,
    required this.aiChatRepository,
    required this.articlesRepository,
  });

  final CatalogRepository catalogRepository;
  final MvpPurchaseRepository? mvpPurchaseRepository;
  final MvpCheckoutRuntime? mvpCheckoutRuntime;
  final MvpOrdersRuntime? mvpOrdersRuntime;

  /// Null when buying needs an account.
  final GuestPurchase? guestPurchase;
  final CartRepository cartRepository;
  final CheckoutRepository checkoutRepository;
  final OrdersRepository ordersRepository;
  final AddressRepository addressRepository;
  final AuthRepository authRepository;
  final NotificationsRepository notificationsRepository;
  final PromotionsRepository promotionsRepository;
  final CustomerAccountRepository customerAccountRepository;
  final GuestOrdersRepository guestOrdersRepository;
  final SupportRepository supportRepository;
  final CustomerCapabilitiesRepository capabilitiesRepository;
  final TraceRepository traceRepository;
  final ReturnsRepository returnsRepository;
  final B2bRepository b2bRepository;
  final ReviewsRepository reviewsRepository;
  final RecommendationsRepository recommendationsRepository;
  final AiChatRepository aiChatRepository;
  final ArticlesRepository articlesRepository;
}

abstract final class RepositoryFactory {
  static AppDependencies create({
    DataSourceMode? mode,
    String? apiBaseUrl,
    TokenStore? tokenStore,
    bool localMvpCheckout = true,
    LocalPasswordHasher? localPasswordHasher,
    bool? identityAuth,
    String? identityBaseUrl,
    Set<String>? identityAuthorizationOrigins,
    IdentityBrowser? identityBrowser,
    IdentitySessionStore? identityStore,
    @visibleForTesting HttpClientAdapter? httpClientAdapter,
  }) {
    final selectedMode = mode ?? AppConfig.dataSourceMode;
    if (!selectedMode.isRemote) {
      return _local(
        localMvpCheckout: localMvpCheckout,
        localPasswordHasher: localPasswordHasher,
      );
    }

    final baseUrl = apiBaseUrl ?? AppConfig.apiBaseUrl;
    if (baseUrl.isEmpty) {
      throw StateError('Remote data source requires a non-empty API base URL.');
    }
    final tokens = tokenStore ?? TokenStore();
    Dio? testDio() => httpClientAdapter == null
        ? null
        : (Dio(BaseOptions(baseUrl: baseUrl))
            ..httpClientAdapter = httpClientAdapter);
    final useIdentity =
        identityAuth ?? const String.fromEnvironment('AUTH_MODE') == 'identity';
    final identity = useIdentity
        ? IdentityAuthRepository(
            api: IdentityApi(
              dio: testDio(),
              baseUri: Uri.parse(
                identityBaseUrl ??
                    const String.fromEnvironment('IDENTITY_BASE_URL'),
              ),
              allowInsecureLocal: const bool.fromEnvironment(
                'IDENTITY_ALLOW_HTTP',
              ),
            ),
            store:
                identityStore ??
                SecureIdentitySessionStore(
                  '${identityBaseUrl ?? const String.fromEnvironment('IDENTITY_BASE_URL')}|$baseUrl',
                ),
            openBrowser: identityBrowser ?? openNativeIdentityBrowser,
            authorizationOrigins:
                identityAuthorizationOrigins ??
                const String.fromEnvironment(
                  'IDENTITY_AUTHORIZATION_ORIGINS',
                ).split(',').where((s) => s.isNotEmpty).toSet(),
            providers: const String.fromEnvironment(
              'IDENTITY_PROVIDERS',
            ).split(',').where((s) => {'google', 'zalo'}.contains(s)).toSet(),
          )
        : null;
    final client = ApiClient(
      dio: testDio(),
      baseUrl: baseUrl,
      tokenStore: tokens,
      accessTokenReader: identity?.accessToken,
      manageCookies: !useIdentity,
    );
    if (identity != null) client.recoverSession = identity.refreshSession;
    // A visitor's credential has its own client: it opens only the guest
    // routes, and never travels together with a customer's.
    final guests = GuestSessions(client, scope: baseUrl);
    final guestClient = ApiClient(
      dio: testDio(),
      baseUrl: baseUrl,
      accessTokenReader: guests.token,
      manageCookies: false,
    );
    final guestOrders = GuestOrderBook(
      sessionId: () => guests.id,
      scope: baseUrl,
      storage: const FlutterSecureStorage(),
      sessionChanges: guests,
    );
    final guestMvpOrders = GuestMvpOrdersRepository(
      guestClient,
      guests,
      guestOrders,
    );
    final guestAddresses = GuestAddressRepository();
    final CartRepository cart = useIdentity
        ? MvpCartRepository(client)
        : RestCartRepository(client);
    final checkout = RestCheckoutRepository(client);
    final aiAccess = GuestFallback(() => identity?.currentUser?.id);
    final capabilities = RestCustomerCapabilitiesRepository(client);
    final AuthRepository auth = identity ?? RestAuthRepository(client, tokens);
    final MvpOrdersRepository? mvpOrders = identity == null
        ? null
        : IdentityMvpOrdersGuard(
            RestMvpOrdersRepository(client),
            () => identity.currentUser,
            guest: guestMvpOrders,
            guestOrders: guestOrders,
          );
    final catalog = RestCatalogRepository(RestCatalogRemoteDataSource(client));
    return AppDependencies(
      catalogRepository: catalog,
      recommendationsRepository: RestRecommendationsRepository(
        client,
        catalog,
        access: aiAccess,
      ),
      articlesRepository: RestArticlesRepository(client),
      aiChatRepository: RestAiChatRepository(
        client,
        customerId: () => identity?.currentUser?.id,
        store: SecureAiConversationStore(baseUrl),
        access: aiAccess,
      ),
      cartRepository: identity == null
          ? cart
          : IdentityCartGuard(
              cart,
              () => identity.currentUser,
              guest: GuestCartRepository(
                MvpCartRepository(guestClient, catalog: client),
                guests,
              ),
              merge: GuestCartMerge(
                customer: client,
                guest: guestClient,
                sessions: guests,
              ),
            ),
      checkoutRepository: identity == null
          ? checkout
          : IdentityCheckoutGuard(checkout, () => identity.currentUser),
      ordersRepository: RestOrdersRepository(client),
      mvpPurchaseRepository: identity == null
          ? null
          : IdentityMvpPurchaseGuard(
              RestMvpPurchaseRepository(client),
              () => identity.currentUser,
              guest: GuestMvpPurchaseRepository(
                RestMvpPurchaseRepository(guestClient),
                guestAddresses,
                guests,
              ),
            ),
      mvpCheckoutRuntime: identity == null
          ? null
          : MvpCheckoutRuntime(
              repository: IdentityMvpCheckoutGuard(
                RestMvpCheckoutRepository(client),
                () => identity.currentUser,
                guest: GuestMvpCheckoutRepository(
                  RestMvpCheckoutRepository(guestClient),
                  guests,
                  guestOrders,
                  guestMvpOrders,
                ),
              ),
              store: const SecureMvpCheckoutStore(),
              scope: 'identity-mvp:$baseUrl',
            ),
      mvpOrdersRuntime: mvpOrders == null
          ? null
          : MvpOrdersRuntime(
              repository: mvpOrders,
              cancellations: const SecureMvpCancellationStore(),
              scope: 'identity-mvp:$baseUrl',
            ),
      guestPurchase: identity == null
          ? null
          : GuestPurchase(
              orders: guestOrders,
              owner: () => 'guest:${guests.id ?? ''}',
              sessionChanges: guests,
              load: () => (guests.token(), guestOrders.load()).wait,
            ),
      addressRepository: identity != null
          ? ShopperAddressRepository(
              customer: ProfileAddressRepository(client),
              guest: guestAddresses,
              signedIn: () => identity.currentUser != null,
            )
          : RestAddressRepository(client),
      authRepository: auth,
      // No notification endpoint exists in the supplied contracts.
      notificationsRepository: const EmptyNotificationsRepository(),
      promotionsRepository: RestPromotionsRepository(client),
      customerAccountRepository: RestCustomerAccountRepository(client),
      guestOrdersRepository: RestGuestOrdersRepository(client),
      supportRepository: RestSupportRepository(
        client,
        currentUser: () => identity?.currentUser,
        linkableOrders: () async => [
          for (final order in (await mvpOrders?.firstPage())?.items ?? const [])
            SupportLinkedOrder(order.id, order.code, order.statusLabel, ''),
        ],
      ),
      capabilitiesRepository: identity == null
          ? capabilities
          : IdentityCapabilitiesGuard(capabilities, () => identity.currentUser),
      traceRepository: RestTraceRepository(client),
      b2bRepository: RestB2bRepository(client),
      reviewsRepository: RestReviewsRepository(client),
      returnsRepository: RestReturnsRepository(
        client,
        customerId: () => identity?.currentUser?.id,
        store: const SecureReturnIntakeStore(),
        scope: 'care-returns:$baseUrl',
      ),
    );
  }

  static AppDependencies _local({
    required bool localMvpCheckout,
    LocalPasswordHasher? localPasswordHasher,
  }) {
    final auth = localMvpCheckout
        ? LocalAuthRepository(hasher: localPasswordHasher)
        : MockAuthRepository();
    final catalog = MockCatalogRepository();
    final cart = InMemoryCartRepository(
      principal: localMvpCheckout ? () => auth.currentUser?.id : null,
    );
    // Local checkout serves visitors as the real service does.
    const guestOwner = 'guest';
    String? shopper() =>
        auth.currentUser?.id ?? (localMvpCheckout ? guestOwner : null);
    final guestOrders = GuestOrderBook(
      sessionId: () => auth.currentUser == null ? guestOwner : null,
    );
    final promotions = MockPromotionsRepository();
    final purchase = LocalMvpPurchaseRepository(
      cart,
      () => shopper() != null,
      principal: shopper,
      vouchers: promotions.vouchers,
      signedIn: () => auth.currentUser != null,
    );
    final orders = MockOrdersRepository(
      authenticated: () => auth.currentUser != null,
      principal: localMvpCheckout ? () => auth.currentUser?.id : null,
    );
    final mvpOrders = LocalMvpOrdersRepository(shopper);
    return AppDependencies(
      catalogRepository: catalog,
      recommendationsRepository: MockRecommendationsRepository(catalog),
      articlesRepository: const MockArticlesRepository(),
      aiChatRepository: MockAiChatRepository(
        catalog,
        () => auth.currentUser?.id,
      ),
      mvpPurchaseRepository: purchase,
      mvpOrdersRuntime: localMvpCheckout
          ? MvpOrdersRuntime(
              repository: mvpOrders,
              cancellations: MemoryMvpCancellationStore(),
              scope: 'local-process-mvp-v1',
              local: true,
            )
          : null,
      mvpCheckoutRuntime: localMvpCheckout
          ? MvpCheckoutRuntime(
              repository: LocalMvpCheckoutRepository(
                purchase,
                shopper,
                onPlaced: (owner, orderId, operationId, quote) async {
                  mvpOrders.record(owner, orderId, operationId, quote);
                  if (owner != guestOwner) return;
                  final order = await mvpOrders.order(orderId);
                  await guestOrders.record(orderId);
                  await guestOrders.describe(order);
                },
              ),
              store: MemoryMvpCheckoutStore(),
              scope: 'local-process-mvp-v1',
              local: true,
            )
          : null,
      guestPurchase: localMvpCheckout
          ? GuestPurchase(
              orders: guestOrders,
              owner: () => guestOwner,
              sessionChanges: guestOrders,
              load: guestOrders.load,
            )
          : null,
      reviewsRepository: MockReviewsRepository(
        catalog: catalog,
        orders: orders,
        currentUser: () => auth.currentUser,
      ),
      cartRepository: cart,
      checkoutRepository: MockCheckoutRepository(onCreated: orders.record),
      ordersRepository: orders,
      addressRepository: InMemoryAddressRepository(
        principal: localMvpCheckout ? () => auth.currentUser?.id : null,
      ),
      authRepository: auth,
      notificationsRepository: LocalNotificationsRepository(),
      promotionsRepository: promotions,
      customerAccountRepository: MockCustomerAccountRepository(
        currentUser: () => auth.currentUser,
        onUpdate: auth.updateUser,
      ),
      guestOrdersRepository: MockGuestOrdersRepository(orders),
      traceRepository: MockTraceRepository(),
      b2bRepository: MockB2bRepository(
        currentUser: () => auth.currentUser,
        onAccepted: orders.recordBusinessOrder,
      ),
      returnsRepository: MockReturnsRepository(
        orders,
        () => auth.currentUser?.id,
        mvpOrders: localMvpCheckout ? mvpOrders : null,
      ),
      capabilitiesRepository: MockCustomerCapabilitiesRepository(
        () => auth.currentUser,
      ),
      supportRepository: MockSupportRepository(
        currentUser: () => auth.currentUser,
        orders: orders,
      ),
    );
  }
}
