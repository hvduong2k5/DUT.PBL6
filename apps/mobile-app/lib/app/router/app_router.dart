import 'package:flutter/material.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/feature_unavailable_page.dart';
import 'package:mobile_app/features/catalog/presentation/search_page.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/data/local_mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_page.dart';
import 'package:mobile_app/features/checkout/domain/mvp_checkout_repository.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_operation_page.dart';
import 'package:mobile_app/features/orders/domain/mvp_orders_repository.dart';
import 'package:mobile_app/features/orders/presentation/mvp_order_cubit.dart';
import 'package:mobile_app/features/orders/presentation/mvp_orders_cubit.dart';
import 'package:mobile_app/features/orders/presentation/mvp_order_page.dart';
import 'package:mobile_app/features/orders/presentation/mvp_orders_page.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_payment_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_payment_page.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/app/router/safe_navigation.dart';
import 'package:mobile_app/core/storage/onboarding_store.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/account/domain/address_repository.dart';
import 'package:mobile_app/features/account/presentation/account_page.dart';
import 'package:mobile_app/features/account/presentation/address_form_page.dart';
import 'package:mobile_app/features/account/presentation/addresses_cubit.dart';
import 'package:mobile_app/features/account/presentation/addresses_page.dart';
import 'package:mobile_app/features/auth/presentation/auth_page.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/domain/auth_repository.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/auth/presentation/recovery_cubit.dart';
import 'package:mobile_app/features/auth/presentation/identity_password_page.dart';
import 'package:mobile_app/features/auth/presentation/recovery_page.dart';
import 'package:mobile_app/features/promotions/domain/promotions_repository.dart';
import 'package:mobile_app/features/promotions/presentation/promotions_cubit.dart';
import 'package:mobile_app/features/promotions/presentation/promotions_page.dart';
import 'package:mobile_app/features/cart/presentation/cart_page.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';
import 'package:mobile_app/features/catalog/presentation/catalog_cubit.dart';
import 'package:mobile_app/features/catalog/presentation/catalog_page.dart';
import 'package:mobile_app/features/catalog/presentation/home_page.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/presentation/article_page.dart';
import 'package:mobile_app/features/articles/presentation/articles_cubit.dart';
import 'package:mobile_app/features/articles/presentation/articles_page.dart';
import 'package:mobile_app/features/catalog/presentation/product_detail_page.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/checkout_repository.dart';
import 'package:mobile_app/features/checkout/presentation/checkout_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/checkout_page.dart';
import 'package:mobile_app/features/checkout/presentation/order_confirmation_page.dart';
import 'package:mobile_app/features/checkout/presentation/payment_page.dart';
import 'package:mobile_app/features/account/domain/customer_account_repository.dart';
import 'package:mobile_app/features/account/presentation/customer_account_gate.dart';
import 'package:mobile_app/features/account/presentation/profile_cubit.dart';
import 'package:mobile_app/features/account/presentation/profile_page.dart';
import 'package:mobile_app/features/account/presentation/loyalty_page.dart';
import 'package:mobile_app/features/orders/domain/guest_order_book.dart';
import 'package:mobile_app/features/orders/domain/guest_orders_repository.dart';
import 'package:mobile_app/features/orders/presentation/guest_lookup_cubit.dart';
import 'package:mobile_app/features/orders/presentation/guest_lookup_page.dart';
import 'package:mobile_app/features/orders/domain/orders_repository.dart';
import 'package:mobile_app/features/orders/presentation/order_detail_page.dart';
import 'package:mobile_app/features/orders/presentation/orders_cubit.dart';
import 'package:mobile_app/features/orders/presentation/orders_page.dart';
import 'package:mobile_app/features/notifications/domain/app_notification.dart';
import 'package:mobile_app/features/notifications/presentation/notifications_cubit.dart';
import 'package:mobile_app/features/notifications/presentation/notifications_page.dart';
import 'package:mobile_app/features/onboarding/presentation/onboarding_page.dart';
import 'package:mobile_app/features/support/domain/support_repository.dart';
import 'package:mobile_app/features/support/presentation/support_cubit.dart';
import 'package:mobile_app/features/support/presentation/support_pages.dart';
import 'package:mobile_app/features/trace/domain/trace_repository.dart';
import 'package:mobile_app/features/trace/presentation/trace_cubit.dart';
import 'package:mobile_app/features/trace/presentation/trace_page.dart';
import 'package:mobile_app/features/orders/presentation/order_actions_pages.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/returns_cubit.dart';
import 'package:mobile_app/features/returns/presentation/return_tools_pages.dart';
import 'package:mobile_app/features/returns/presentation/returns_pages.dart';
import 'package:mobile_app/features/b2b/domain/b2b_repository.dart';
import 'package:mobile_app/features/b2b/presentation/b2b_cubits.dart';
import 'package:mobile_app/features/b2b/presentation/b2b_pages.dart';
import 'package:mobile_app/features/auth/presentation/capabilities_cubit.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_cubit.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_page.dart';

GoRouter createAppRouter({
  required OnboardingStore onboardingStore,
  bool onboardingCompleted = true,
  String? initialLocation,
  AppFeatures? features,
}) => GoRouter(
  initialLocation:
      initialLocation ??
      (onboardingCompleted ? AppRoutes.home : AppRoutes.onboarding),
  // Features without a public API are never reached, even by deep link.
  redirect: (context, state) {
    final feature = AppFeatures.forPath(state.uri.path);
    if (feature == null || (features ?? AppFeatures.current).enabled(feature)) {
      return null;
    }
    // The device lists its own guest orders without the lookup service.
    if (feature == AppFeature.guestOrderLookup &&
        context.read<GuestPurchase?>() != null) {
      return null;
    }
    return '${AppRoutes.unavailable}?feature=${feature.name}';
  },
  routes: [
    GoRoute(
      path: AppRoutes.unavailable,
      builder: (context, state) => SafeBackScope(
        child: FeatureUnavailablePage(
          feature: AppFeature.values
              .where((f) => f.name == state.uri.queryParameters['feature'])
              .firstOrNull,
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.b2b,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          capability: 'B2B_QUOTE_CREATE',
          requireB2b: true,
          returnLocation: AppRoutes.b2b,
          child: BlocProvider(
            create: (_) =>
                B2bRequestCubit(context.read<B2bRepository>())..load(),
            child: const B2bRequestPage(),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.b2bQuote,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          capability: 'B2B_QUOTE_VIEW',
          requireB2b: true,
          returnLocation: state.uri.toString(),
          child: BlocProvider(
            create: (_) => B2bQuoteCubit(
              context.read<B2bRepository>(),
              mayAccept: () {
                final caps = context.read<CapabilitiesCubit>().state;
                return caps.projection?.actor == 'B2B' &&
                    caps.allows('B2B_QUOTE_ACCEPT');
              },
            )..load(state.pathParameters['id']!),
            child: B2bQuotePage(quoteId: state.pathParameters['id']!),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.returnRequest,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          capability: 'ORDER_HISTORY_VIEW',
          returnLocation: state.uri.toString(),
          child: BlocProvider(
            create: (_) =>
                ReturnsCubit(context.read<ReturnsRepository>())
                  ..load(state.pathParameters['id']!),
            child: ReturnRequestPage(orderId: state.pathParameters['id']!),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.returnCases,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          capability: 'ORDER_HISTORY_VIEW',
          returnLocation: AppRoutes.returnCases,
          child: BlocProvider(
            create: (_) =>
                ReturnCasesCubit(context.read<ReturnsRepository>())..load(),
            child: const ReturnCasesPage(),
          ),
        ),
      ),
    ),
    // Before the case route, which would read these names as a case id.
    for (final (path, page) in [
      (
        AppRoutes.returnCreate,
        (String orderId) => BlocProvider(
          create: (context) => ReturnsCubit(context.read<ReturnsRepository>()),
          child: ReturnRequestPage.standalone(orderId: orderId),
        ),
      ),
      (
        AppRoutes.returnPrepare,
        (String orderId) => ReturnPreparePage(orderId: orderId),
      ),
      (
        AppRoutes.returnIntakes,
        (String orderId) => ReturnIntakesPage(orderId: orderId),
      ),
    ])
      GoRoute(
        path: path,
        builder: (context, state) => SafeBackScope(
          child: CustomerAccountGate(
            capability: 'ORDER_HISTORY_VIEW',
            returnLocation: state.uri.toString(),
            child: page(state.uri.queryParameters['orderId'] ?? ''),
          ),
        ),
      ),
    GoRoute(
      path: AppRoutes.returnCase,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          capability: 'ORDER_HISTORY_VIEW',
          returnLocation: state.uri.toString(),
          child: ReturnCasePage(caseId: state.pathParameters['id']!),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.orderTracking,
      builder: (context, state) => SafeBackScope(
        child: OrderTrackingPage(orderId: state.pathParameters['id']!),
      ),
    ),
    GoRoute(
      path: AppRoutes.assistant,
      builder: (context, state) => SafeBackScope(
        // Each owner has their own conversation, so a new user rebuilds it.
        child: BlocProvider(
          key: ValueKey(context.watch<AuthCubit>().state.user?.id),
          create: (_) => AiChatCubit(context.read<AiChatRepository>())..open(),
          child: const AiChatPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.articles,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) =>
              ArticlesCubit(context.read<ArticlesRepository>())..load(),
          child: const ArticlesPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.article,
      builder: (context, state) {
        final slug = state.pathParameters['slug']!;
        return SafeBackScope(
          child: BlocProvider(
            key: ValueKey(slug),
            create: (_) =>
                ArticleCubit(context.read<ArticlesRepository>())..load(slug),
            child: ArticlePage(slug: slug),
          ),
        );
      },
    ),
    GoRoute(
      path: AppRoutes.trace,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) => TraceCubit(context.read<TraceRepository>()),
          child: const TracePage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.traceDetail,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          key: ValueKey(state.pathParameters['code']),
          create: (_) =>
              TraceCubit(context.read<TraceRepository>())
                ..lookup(state.pathParameters['code']!),
          child: TracePage(initialCode: state.pathParameters['code']!),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.supportRequest,
      builder: (context, state) => SafeBackScope(
        child: _SupportGate(
          returnLocation: AppRoutes.supportRequest,
          child: BlocProvider(
            create: (_) =>
                SupportCubit(context.read<SupportRepository>())..loadContext(),
            child: const SupportRequestPage(),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.supportTickets,
      builder: (context, state) => SafeBackScope(
        child: _SupportGate(
          returnLocation: AppRoutes.supportTickets,
          child: BlocProvider(
            create: (_) =>
                SupportTicketsCubit(context.read<SupportRepository>())..load(),
            child: const SupportTicketsPage(),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.supportTicket,
      builder: (context, state) => SafeBackScope(
        child: _SupportGate(
          returnLocation: state.uri.toString(),
          child: BlocProvider(
            create: (_) =>
                SupportCubit(context.read<SupportRepository>())
                  ..loadTicket(state.pathParameters['id']!),
            child: SupportTicketPage(ticketId: state.pathParameters['id']!),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.guestOrderLookup,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) =>
              GuestLookupCubit(context.read<GuestOrdersRepository>()),
          child: GuestLookupPage(
            deviceOrders: context.read<GuestPurchase?>()?.orders,
            verification: (features ?? AppFeatures.current).enabled(
              AppFeature.guestOrderLookup,
            ),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.profile,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.profile,
          child: BlocProvider(
            create: (_) =>
                ProfileCubit(context.read<CustomerAccountRepository>())..load(),
            child: const ProfilePage(),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.password,
      builder: (context, state) => const SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.password,
          signedInOnly: true,
          child: IdentityPasswordPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.loyalty,
      builder: (context, state) => const SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.loyalty,
          child: LoyaltyPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.payment,
      builder: (context, state) => SafeBackScope(
        child: _useMvpOrder(context, state.pathParameters['id'])
            ? _OrderGate(
                orderId: state.pathParameters['id']!,
                returnLocation: state.uri.toString(),
                builder: (context, guest) {
                  final runtime = context.read<MvpOrdersRuntime?>()!,
                      auth = context.read<AuthCubit>();
                  return BlocProvider(
                    key: ValueKey(
                      'payment:${auth.state.user?.id}:${state.pathParameters['id']}',
                    ),
                    create: (_) => MvpPaymentCubit(
                      runtime.repository,
                      state.pathParameters['id']!,
                      () => auth.state.user?.id ?? (guest ? 'guest' : null),
                    )..load(),
                    child: MvpPaymentPage(local: runtime.local),
                  );
                },
              )
            : PaymentPage(
                orderId: state.pathParameters['id']!,
                confirmation: state.extra as OrderConfirmation?,
              ),
      ),
    ),
    GoRoute(
      path: AppRoutes.promotions,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) => PromotionsCubit(
            context.read<PromotionsRepository>(),
            subtotal:
                int.tryParse(state.uri.queryParameters['subtotal'] ?? '') ?? 0,
          )..load(),
          child: PromotionsPage(
            checkoutSubtotal: int.tryParse(
              state.uri.queryParameters['subtotal'] ?? '',
            ),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.onboarding,
      builder: (context, state) => OnboardingPage(store: onboardingStore),
    ),
    GoRoute(
      path: AppRoutes.home,
      builder: (context, state) => BlocProvider(
        create: (_) => CatalogCubit(context.read<CatalogRepository>())..load(),
        child: const HomePage(),
      ),
    ),
    GoRoute(
      path: AppRoutes.catalog,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          key: ValueKey(state.uri.toString()),
          create: (_) => CatalogCubit(
            context.read<CatalogRepository>(),
            initialQuery: state.uri.queryParameters['q'] ?? '',
            initialCategoryId: state.uri.queryParameters['category'] ?? 'all',
          )..load(),
          child: CatalogPage(
            initialQuery: state.uri.queryParameters['q'] ?? '',
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.search,
      builder: (context, state) {
        final query = state.uri.queryParameters['q'] ?? '';
        return SafeBackScope(
          child: BlocProvider(
            key: ValueKey(state.uri.toString()),
            create: (_) {
              final cubit = CatalogCubit(
                context.read<CatalogRepository>(),
                initialQuery: query,
              );
              if (query.trim().isNotEmpty) cubit.load();
              return cubit;
            },
            child: SearchPage(initialQuery: query),
          ),
        );
      },
    ),
    GoRoute(
      path: AppRoutes.product,
      builder: (context, state) => SafeBackScope(
        child: ProductDetailPage(productId: state.pathParameters['id']!),
      ),
    ),
    GoRoute(
      path: AppRoutes.cart,
      builder: (context, state) => SafeBackScope(
        child: CartPage(
          quoteEnabled: context.read<MvpPurchaseRepository?>() != null,
          checkoutEnabled: context.read<MvpCheckoutRuntime?>() != null,
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.quoteReview,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.quoteReview,
          allowGuest: context.read<GuestPurchase?>() != null,
          child: Builder(
            builder: (context) {
              final repository = context.read<MvpPurchaseRepository?>();
              if (repository == null) {
                return Scaffold(
                  appBar: const AppMobileHeader(
                    title: 'Báo giá cả giỏ',
                    showBack: true,
                  ),
                  body: AppEmptyView(
                    title: 'Báo giá chưa khả dụng',
                    message: 'Vui lòng quay lại giỏ hàng và thử lại sau.',
                    action: TextButton(
                      onPressed: () => context.go(AppRoutes.cart),
                      child: const Text('Về giỏ hàng'),
                    ),
                  ),
                );
              }
              return BlocProvider(
                create: (_) => MvpQuoteCubit(repository)..load(),
                child: MvpQuotePage(
                  localPreview: repository is LocalMvpPurchaseRepository,
                  checkoutEnabled: context.read<MvpCheckoutRuntime?>() != null,
                  guest: context.read<AuthCubit>().state.user == null,
                ),
              );
            },
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.checkoutOperation,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.checkoutOperation,
          allowGuest: context.read<GuestPurchase?>() != null,
          child: context.read<MvpCheckoutRuntime?>() == null
              ? const Scaffold(
                  body: AppEmptyView(
                    title: 'Yêu cầu chưa khả dụng',
                    message: 'Vui lòng quay lại giỏ hàng.',
                  ),
                )
              : MvpOperationPage(
                  localPreview: context.read<MvpCheckoutRuntime?>()!.local,
                ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.checkout,
      redirect: (context, state) => context.read<MvpCheckoutRuntime?>() != null
          ? AppRoutes.quoteReview
          : null,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) {
            final cubit = CheckoutCubit(
              context.read<CheckoutRepository>(),
              Cart(
                id: context.read<CartCubit>().state.cart.id,
                items: context
                    .read<CartCubit>()
                    .state
                    .cart
                    .items
                    .where(
                      (line) =>
                          (state.uri.queryParameters['items'] ?? '')
                              .split(',')
                              .contains(line.itemId) &&
                          line.product.inStock &&
                          line.variant.stock > 0,
                    )
                    .toList(),
              ),
            );
            cubit.loadLocations();
            if (context.read<AuthCubit>().state.status ==
                AuthStatus.authenticated) {
              cubit.loadSavedAddress(context.read<AddressRepository>());
            }
            return cubit;
          },
          child: const CheckoutPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.orderConfirmation,
      redirect: (context, state) =>
          _useMvpOrder(context, state.pathParameters['id'])
          ? '/orders/${state.pathParameters['id']}'
          : null,
      builder: (context, state) => SafeBackScope(
        child: OrderConfirmationPage(
          orderId: state.pathParameters['id']!,
          confirmation: state.extra as OrderConfirmation?,
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.orders,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.orders,
          child: context.read<MvpOrdersRuntime?>() != null
              ? Builder(
                  builder: (context) {
                    final runtime = context.read<MvpOrdersRuntime?>()!,
                        auth = context.read<AuthCubit>();
                    return BlocProvider(
                      key: ValueKey('orders:${auth.state.user?.id}'),
                      create: (_) => MvpOrdersCubit(
                        runtime.repository,
                        () => auth.state.user?.id,
                      )..load(),
                      child: MvpOrdersPage(local: runtime.local),
                    );
                  },
                )
              : BlocProvider(
                  create: (_) =>
                      OrdersCubit(context.read<OrdersRepository>())..load(),
                  child: const OrdersPage(),
                ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.orderDetail,
      builder: (context, state) => SafeBackScope(
        child: _useMvpOrder(context, state.pathParameters['id'])
            ? _OrderGate(
                orderId: state.pathParameters['id']!,
                returnLocation: state.uri.toString(),
                builder: (context, guest) {
                  final runtime = context.read<MvpOrdersRuntime?>()!,
                      auth = context.read<AuthCubit>();
                  return BlocProvider(
                    key: ValueKey(
                      'order:${auth.state.user?.id}:${state.pathParameters['id']}',
                    ),
                    create: (_) => MvpOrderCubit(
                      runtime,
                      state.pathParameters['id']!,
                      () => auth.state.user?.id ?? (guest ? 'guest' : null),
                    )..load(),
                    child: MvpOrderPage(local: runtime.local, guest: guest),
                  );
                },
              )
            : OrderDetailPage(orderId: state.pathParameters['id']!),
      ),
    ),
    GoRoute(
      path: AppRoutes.account,
      builder: (context, state) => const SafeBackScope(child: AccountPage()),
    ),
    GoRoute(
      path: AppRoutes.addresses,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.addresses,
          child: BlocProvider(
            create: (_) =>
                AddressesCubit(context.read<AddressRepository>())..load(),
            child: const AddressesPage(),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.addressForm,
      builder: (context, state) => SafeBackScope(
        child: CustomerAccountGate(
          returnLocation: AppRoutes.addressForm,
          allowGuest: context.read<GuestPurchase?>() != null,
          child: Builder(
            builder: (context) => AddressFormPage(
              address: state.extra as Address?,
              guest: context.read<AuthCubit>().state.user == null,
            ),
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.notifications,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          create: (_) =>
              NotificationsCubit(context.read<NotificationsRepository>())
                ..load(),
          child: const NotificationsPage(),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.login,
      builder: (context, state) => SafeBackScope(
        child: AuthPage(
          register: false,
          returnLocation: safeAuthReturnLocation(
            state.uri.queryParameters['returnUrl'],
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.register,
      builder: (context, state) => SafeBackScope(
        child: AuthPage(
          register: true,
          returnLocation: safeAuthReturnLocation(
            state.uri.queryParameters['returnUrl'],
          ),
        ),
      ),
    ),
    GoRoute(
      path: AppRoutes.recovery,
      builder: (context, state) => SafeBackScope(
        child: BlocProvider(
          key: ValueKey(state.uri.toString()),
          create: (_) => RecoveryCubit(context.read<AuthRepository>()),
          child: RecoveryPage(
            returnLocation: safeAuthReturnLocation(
              state.uri.queryParameters['returnUrl'],
            ),
            recoveryToken: state.uri.queryParameters['recoveryToken'],
          ),
        ),
      ),
    ),
  ],
);

bool _useMvpOrder(BuildContext context, String? id) {
  final runtime = context.read<MvpOrdersRuntime?>();
  // Existing guest/B2B fixtures have non-UUID IDs and retain their own auth checks.
  // This exception is local-only; it never downgrades a real MVP request.
  final uuid = RegExp(r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$');
  return runtime != null && !(runtime.local && !uuid.hasMatch(id ?? ''));
}

/// An order opens for the account that owns it, or on the device that placed
/// it without an account. Everyone else signs in first.
class _OrderGate extends StatelessWidget {
  const _OrderGate({
    required this.orderId,
    required this.returnLocation,
    required this.builder,
  });
  final String orderId, returnLocation;
  final Widget Function(BuildContext context, bool guest) builder;
  @override
  Widget build(BuildContext context) {
    final account = CustomerAccountGate(
      returnLocation: returnLocation,
      capability: 'ORDER_HISTORY_VIEW',
      child: Builder(builder: (context) => builder(context, false)),
    );
    final orders = context.read<GuestPurchase?>()?.orders;
    if (orders == null) return account;
    return ListenableBuilder(
      listenable: orders,
      builder: (context, _) =>
          orders.contains(orderId) ? builder(context, true) : account,
    );
  }
}

/// Real tickets need a customer session; local mode also serves guests.
class _SupportGate extends StatelessWidget {
  const _SupportGate({required this.returnLocation, required this.child});
  final String returnLocation;
  final Widget child;
  @override
  Widget build(BuildContext context) =>
      context.read<SupportRepository>().requiresLogin
      ? CustomerAccountGate(
          capability: 'SUPPORT_CREATE',
          returnLocation: returnLocation,
          child: child,
        )
      // Local tickets belong to an account too, so wait until it is known.
      : BlocSelector<AuthCubit, AuthState, bool>(
          selector: (state) => state.status == AuthStatus.restoring,
          builder: (context, restoring) =>
              restoring ? const Scaffold(body: AppLoadingView()) : child,
        );
}
