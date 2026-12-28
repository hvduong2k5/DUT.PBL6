import 'package:flutter/material.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/features/account/presentation/account_activation_view.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/auth/presentation/purchase_access_banner.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_product_image.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/core/theme/app_radius.dart';
import 'package:mobile_app/core/theme/app_spacing.dart';
import 'package:mobile_app/core/widgets/app_bottom_navigation.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/quantity_stepper.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_checkout_cubit.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';
import 'package:mobile_app/features/recommendations/presentation/recommendation_rail.dart';

class CartPage extends StatelessWidget {
  const CartPage({
    super.key,
    this.quoteEnabled = false,
    this.checkoutEnabled = false,
  });
  final bool quoteEnabled, checkoutEnabled;
  Future<void> _clear(BuildContext context) async {
    final cubit = context.read<CartCubit>();
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Dọn giỏ hàng?'),
        content: const Text(
          'Bạn có chắc muốn xóa toàn bộ sản phẩm khỏi giỏ hàng?',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Giữ lại'),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Xóa toàn bộ'),
          ),
        ],
      ),
    );
    if (confirmed == true &&
        context.mounted &&
        !cubit.isClosed &&
        !cubit.state.pending) {
      await cubit.clear();
    }
  }

  @override
  Widget build(BuildContext context) => BlocBuilder<CartCubit, CartState>(
    builder: (context, state) {
      final cart = state.cart;
      final checkout = checkoutEnabled
          ? context.watch<MvpCheckoutCubit>().state
          : null;
      final continuing =
          checkout?.unresolved == true || checkout?.storageBlocked == true;
      return Scaffold(
        appBar: AppMobileHeader(
          title: cart.items.isEmpty
              ? 'Giỏ hàng'
              : 'Giỏ hàng (${cart.totalItems} món)',
          // Cart is a tab: show back only when it was pushed (e.g. from a product).
          showBack: GoRouter.of(context).canPop(),
          showNotifications: true,
        ),
        body: HeritageSurface(
          child: switch (state.status) {
            CartStatus.initial || CartStatus.loading => const AppLoadingView(),
            CartStatus.failure
                when state.failure?.code == 'CUSTOMER_VERIFICATION_REQUIRED' =>
              const AccountActivationView(),
            CartStatus.failure
                when state.failure?.kind == FailureKind.unauthenticated =>
              AppEmptyView(
                title: 'Đăng nhập để xem giỏ hàng',
                message:
                    'Giỏ hàng được lưu theo tài khoản của bạn để dùng trên mọi thiết bị.',
                icon: Icons.shopping_bag_outlined,
                action: AppPrimaryButton(
                  label: 'Đăng nhập',
                  onPressed: () =>
                      context.go(authLocation(AppRoutes.login, AppRoutes.cart)),
                ),
              ),
            CartStatus.failure => AppErrorView(
              message: state.message ?? 'Không thể tải giỏ hàng.',
              onRetry: context.read<CartCubit>().load,
            ),
            _ when cart.items.isEmpty => AppEmptyView(
              title: 'Giỏ hàng trống',
              message:
                  cart.merge?.message ??
                  'Bạn chưa có sản phẩm nào trong giỏ. Khám phá những món quà mang hương vị xứ Huế.',
              icon: Icons.shopping_bag_outlined,
              action: Column(
                children: [
                  SizedBox(
                    width: 220,
                    child: AppPrimaryButton(
                      label: 'Khám phá sản phẩm',
                      icon: Icons.arrow_forward,
                      onPressed: () => context.go(AppRoutes.catalog),
                    ),
                  ),
                  if (cart.merge?.retry ?? false) const _RetryMerge(),
                ],
              ),
            ),
            _ => ListView(
              padding: const EdgeInsets.fromLTRB(
                AppSpacing.md,
                AppSpacing.xs,
                AppSpacing.md,
                120,
              ),
              children: [
                if (!checkoutEnabled)
                  CheckboxListTile(
                    contentPadding: EdgeInsets.zero,
                    title: const Text('Chọn tất cả sản phẩm khả dụng'),
                    subtitle: Text(
                      'Đã chọn ${state.selectedIds.length}/${state.availableIds.length} dòng',
                    ),
                    value:
                        state.availableIds.isNotEmpty &&
                        state.selectedIds.length == state.availableIds.length,
                    onChanged: state.pending
                        ? null
                        : (_) => context.read<CartCubit>().toggleAll(),
                  ),
                Align(
                  alignment: Alignment.centerRight,
                  child: TextButton.icon(
                    onPressed: state.pending ? null : () => _clear(context),
                    icon: const Icon(Icons.delete_outline),
                    label: const Text('Dọn giỏ hàng'),
                  ),
                ),
                if (cart.merge case final merge?) ...[
                  Semantics(liveRegion: true, child: Text(merge.message)),
                  if (merge.retry) const _RetryMerge(),
                  const SizedBox(height: 12),
                ],
                if (state.message != null)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 12),
                    child: Semantics(
                      liveRegion: true,
                      child: Text(
                        state.message!,
                        style: const TextStyle(color: AppColors.darkRed),
                      ),
                    ),
                  ),
                if (quoteEnabled && !checkoutEnabled)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 16),
                    child: OutlinedButton(
                      onPressed: state.pending
                          ? null
                          : () => context.push(AppRoutes.quoteReview),
                      child: const Text('Xem báo giá cả giỏ'),
                    ),
                  ),
                const PurchaseAccessBanner(),
                for (final line in cart.items)
                  _CartLineTile(
                    line: line,
                    selected: state.selectedIds.contains(line.itemId),
                    available: state.availableIds.contains(line.itemId),
                    pending:
                        state.pending ||
                        !context.watch<AuthCubit>().state.canPurchase,
                    selectionEnabled: !checkoutEnabled,
                  ),
                HeritageFrame(
                  level: HeritageFrameLevel.functional,
                  padding: const EdgeInsets.all(AppSpacing.md),
                  child: Column(
                    children: [
                      const Row(
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: [
                          Expanded(
                            child: Text(
                              'Tóm tắt đơn hàng',
                              style: TextStyle(fontWeight: FontWeight.bold),
                            ),
                          ),
                          Text('Tạm tính'),
                        ],
                      ),
                      const Divider(height: AppSpacing.lg),
                      Row(
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: [
                          Expanded(child: Text('${cart.totalItems} sản phẩm')),
                          Flexible(
                            child: Text(
                              cart.subtotal.format(),
                              textAlign: TextAlign.end,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: AppSpacing.xs),
                      if (!checkoutEnabled)
                        Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            const Expanded(
                              child: Text(
                                'Hàng đã chọn',
                                style: TextStyle(fontWeight: FontWeight.bold),
                              ),
                            ),
                            Flexible(
                              child: Text(
                                state.selectedCart.subtotal.format(),
                                style: Theme.of(context).textTheme.titleLarge,
                                textAlign: TextAlign.end,
                              ),
                            ),
                          ],
                        ),
                      const SizedBox(height: 12),
                      const Text(
                        'Tạm tính chưa gồm phí vận chuyển và ưu đãi. Giá và khả dụng được kiểm tra lại khi đặt hàng.',
                        style: TextStyle(
                          fontSize: 13,
                          color: AppColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
                RecommendationRail(
                  placement: RecommendationPlacement.cart,
                  skuCodes: [for (final line in cart.items) line.variant.sku],
                ),
              ],
            ),
          },
        ),
        bottomSheet: cart.items.isEmpty && !continuing
            ? null
            : SafeArea(
                top: false,
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppSpacing.md,
                    vertical: AppSpacing.sm,
                  ),
                  decoration: const BoxDecoration(
                    color: AppColors.ivory,
                    border: Border(top: BorderSide(color: AppColors.border)),
                  ),
                  child: Row(
                    children: [
                      Expanded(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              checkoutEnabled
                                  ? 'Cả giỏ ${cart.totalItems} món:'
                                  : 'Đã chọn ${state.selectedCart.totalItems} món:',
                              style: Theme.of(context).textTheme.bodySmall,
                            ),
                            Text(
                              (checkoutEnabled ? cart : state.selectedCart)
                                  .subtotal
                                  .format(),
                              style: const TextStyle(
                                fontSize: 18,
                                fontWeight: FontWeight.bold,
                                color: AppColors.brickRed,
                              ),
                            ),
                          ],
                        ),
                      ),
                      SizedBox(
                        width: 176,
                        child: AppPrimaryButton(
                          label: checkoutEnabled
                              ? (continuing ? 'Tiếp tục đơn' : 'Xem báo giá')
                              : 'Thanh toán',
                          onPressed:
                              !context.watch<AuthCubit>().state.canPurchase ||
                                  state.pending ||
                                  (!continuing &&
                                      state.exceedsStock(
                                        checkoutEnabled
                                            ? cart
                                            : state.selectedCart,
                                      )) ||
                                  (!checkoutEnabled &&
                                      state.selectedIds.isEmpty)
                              ? null
                              : checkoutEnabled
                              ? () => context.push(
                                  continuing
                                      ? AppRoutes.checkoutOperation
                                      : AppRoutes.quoteReview,
                                )
                              : () => context.push(
                                  Uri(
                                    path: AppRoutes.checkout,
                                    queryParameters: {
                                      'items': state.selectedIds.join(','),
                                    },
                                  ).toString(),
                                ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
        bottomNavigationBar: AppBottomNavigation(
          active: AppNavTab.cart,
          cartCount: cart.totalItems,
        ),
      );
    },
  );
}

class _RetryMerge extends StatelessWidget {
  const _RetryMerge();
  @override
  Widget build(BuildContext context) => TextButton(
    onPressed: context.read<CartCubit>().load,
    child: const Text('Gộp lại giỏ hàng'),
  );
}

class _CartLineTile extends StatelessWidget {
  const _CartLineTile({
    required this.line,
    required this.selected,
    required this.available,
    required this.pending,
    this.selectionEnabled = true,
  });
  final CartLine line;
  final bool selected;
  final bool available;
  final bool pending;
  final bool selectionEnabled;
  @override
  Widget build(BuildContext context) => Card(
    margin: const EdgeInsets.only(bottom: AppSpacing.sm),
    child: Padding(
      padding: const EdgeInsets.all(AppSpacing.sm),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Column(
            children: [
              Container(
                width: 64,
                height: 64,
                decoration: BoxDecoration(
                  color: AppColors.muted,
                  borderRadius: BorderRadius.circular(AppRadius.large),
                ),
                clipBehavior: Clip.antiAlias,
                child: AppProductImage(
                  url: line.product.imageUrl,
                  label: line.product.name,
                ),
              ),
              if (selectionEnabled)
                Checkbox(
                  value: selected,
                  semanticLabel: 'Chọn ${line.product.name} để thanh toán',
                  onChanged: pending || !available
                      ? null
                      : (_) => context.read<CartCubit>().toggle(line.itemId),
                ),
            ],
          ),
          const SizedBox(width: AppSpacing.sm),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  line.product.name,
                  maxLines: 2,
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
                Text(
                  line.variant.name,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                if (!available)
                  const Text(
                    'Quy cách hiện không khả dụng.',
                    style: TextStyle(color: AppColors.darkRed, fontSize: 13),
                  ),
                Text(
                  line.subtotal.format(),
                  style: const TextStyle(
                    color: AppColors.brickRed,
                    fontWeight: FontWeight.bold,
                  ),
                ),
                if (available && line.variant.stockKnown)
                  line.quantity > line.variant.stock
                      ? Text(
                          'Chỉ còn ${line.variant.stock} sản phẩm, vui lòng giảm số lượng.',
                          style: const TextStyle(
                            color: AppColors.darkRed,
                            fontSize: 13,
                          ),
                        )
                      : Text(
                          'Còn ${line.variant.stock} sản phẩm.',
                          style: const TextStyle(
                            color: AppColors.textMuted,
                            fontSize: 13,
                          ),
                        ),
                Row(
                  children: [
                    QuantityStepper(
                      value: line.quantity,
                      max: purchaseLimit(line.variant),
                      onChanged: pending || !available
                          ? null
                          : (quantity) => context.read<CartCubit>().update(
                              line.itemId,
                              quantity,
                            ),
                    ),
                    const Spacer(),
                    IconButton(
                      onPressed: pending
                          ? null
                          : () => context.read<CartCubit>().remove(line.itemId),
                      icon: const Icon(Icons.delete_outline),
                      tooltip: 'Xóa sản phẩm',
                      constraints: const BoxConstraints.tightFor(
                        width: 44,
                        height: 44,
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    ),
  );
}
