import 'dart:math';
import 'package:flutter/material.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/auth/presentation/purchase_access_banner.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:google_fonts/google_fonts.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/theme/app_radius.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_section_header.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/core/theme/app_spacing.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/app_snackbar.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';
import 'package:mobile_app/core/widgets/app_product_image.dart';
import 'package:mobile_app/features/reviews/domain/reviews_repository.dart';
import 'package:mobile_app/features/reviews/presentation/reviews_cubits.dart';
import 'package:mobile_app/features/reviews/presentation/product_reviews_section.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';
import 'package:mobile_app/features/recommendations/presentation/recommendation_rail.dart';

class ProductDetailPage extends StatefulWidget {
  const ProductDetailPage({super.key, required this.productId});
  final String productId;
  @override
  State<ProductDetailPage> createState() => _ProductDetailPageState();
}

class _ProductDetailPageState extends State<ProductDetailPage> {
  late Future<Product> _future;
  int _quantity = 1;
  ProductVariant? _chosenVariant;
  int _imageIndex = 0;
  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant ProductDetailPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.productId != widget.productId) {
      _quantity = 1;
      _load();
    }
  }

  void _load() {
    _chosenVariant = null;
    _imageIndex = 0;
    _future = context.read<CatalogRepository>().product(widget.productId);
  }

  /// The customer's choice, or the first variant that can be bought.
  ProductVariant? _variantOf(Product product) =>
      _chosenVariant ??
      product.variants.where((variant) => variant.stock > 0).firstOrNull;

  int _inCart(CartState state, ProductVariant? variant) =>
      state.cart.items
          .where((line) => line.variant.sku == variant?.sku)
          .firstOrNull
          ?.quantity ??
      0;

  /// How many more can be added: limited by stock, the order limit and the cart.
  int _remaining(CartState state, ProductVariant? variant) => variant == null
      ? 0
      : max(
          0,
          min(variant.stock, maxCartItemQuantity) - _inCart(state, variant),
        );

  String? _limitNote(CartState state, ProductVariant? variant) {
    if (variant == null) return null;
    final inCart = _inCart(state, variant);
    if (_remaining(state, variant) == 0) {
      return 'Trong giỏ đã có $inCart, đủ số lượng có thể mua.';
    }
    final limit = variant.stock < maxCartItemQuantity
        ? 'Chỉ còn ${variant.stock} sản phẩm'
        : _quantity >= _remaining(state, variant)
        ? 'Tối đa $maxCartItemQuantity sản phẩm mỗi quy cách'
        : null;
    if (inCart == 0) return limit == null ? null : '$limit.';
    return limit == null
        ? 'Trong giỏ đã có $inCart.'
        : '$limit, trong giỏ đã có $inCart.';
  }

  Future<void> _addToCart(
    Product product,
    ProductVariant variant,
    int quantity,
  ) async {
    final cart = context.read<CartCubit>(), router = GoRouter.of(context);
    final added = await cart.add(product, variant, quantity: quantity);
    if (!mounted) return;
    if (added) {
      setState(() => _quantity = 1);
      AppSnackBar.success(
        context,
        'Đã thêm vào giỏ hàng',
        action: (label: 'Xem giỏ', onPressed: () => router.go(AppRoutes.cart)),
      );
      return;
    }
    final failure = cart.state.failure;
    if (failure?.kind == FailureKind.unauthenticated) {
      AppSnackBar.error(
        context,
        'Đăng nhập để thêm vào giỏ hàng.',
        action: (
          label: 'Đăng nhập',
          onPressed: () => router.go(
            authLocation(AppRoutes.login, '/product/${widget.productId}'),
          ),
        ),
      );
      return;
    }
    AppSnackBar.error(
      context,
      cart.state.message ?? 'Chưa thể thêm sản phẩm.',
      action: failure?.code == 'CUSTOMER_VERIFICATION_REQUIRED'
          ? (
              label: 'Đến hồ sơ',
              onPressed: () => router.push(AppRoutes.profile),
            )
          : null,
    );
  }

  @override
  Widget build(BuildContext context) => BlocBuilder<CartCubit, CartState>(
    builder: (context, cartState) => Scaffold(
      appBar: AppMobileHeader(
        title: 'Chi tiết sản phẩm',
        showBack: true,
        cartCount: cartState.cart.totalItems,
        onCart: () => context.go(AppRoutes.cart),
      ),
      body: HeritageSurface(
        child: FutureBuilder<Product>(
          future: _future,
          builder: (context, snapshot) {
            if (snapshot.connectionState != ConnectionState.done) {
              return const AppLoadingView();
            }
            if (snapshot.hasError || snapshot.data == null) {
              return AppErrorView(
                message: 'Không thể tải thông tin sản phẩm.',
                onRetry: () => setState(_load),
              );
            }
            final product = snapshot.data!;
            final variant = _variantOf(product);
            final remaining = _remaining(cartState, variant);
            final int quantity = min(_quantity, max(1, remaining));
            final note = _limitNote(cartState, variant);
            final images = product.images.isEmpty
                ? [product.imageUrl]
                : product.images;
            return ListView(
              padding: const EdgeInsets.fromLTRB(
                AppSpacing.md,
                AppSpacing.xs,
                AppSpacing.md,
                AppSpacing.lg,
              ),
              children: [
                HeritageFrame(
                  level: HeritageFrameLevel.plaque,
                  padding: const EdgeInsets.all(10),
                  child: SizedBox(
                    height: 290,
                    width: double.infinity,
                    child: AppProductImage(
                      url: images[_imageIndex],
                      label: product.name,
                    ),
                  ),
                ),
                if (images.length > 1) ...[
                  const SizedBox(height: 12),
                  SizedBox(
                    height: 76,
                    child: ListView.separated(
                      scrollDirection: Axis.horizontal,
                      itemCount: images.length,
                      separatorBuilder: (_, _) => const SizedBox(width: 8),
                      itemBuilder: (context, index) => Semantics(
                        selected: index == _imageIndex,
                        button: true,
                        label:
                            'Ảnh sản phẩm ${index + 1} trên ${images.length}',
                        child: InkWell(
                          onTap: () => setState(() => _imageIndex = index),
                          child: Container(
                            width: 76,
                            padding: const EdgeInsets.all(3),
                            decoration: BoxDecoration(
                              border: Border.all(
                                color: index == _imageIndex
                                    ? AppColors.brandBrown
                                    : AppColors.border,
                              ),
                              borderRadius: BorderRadius.circular(
                                AppRadius.medium,
                              ),
                            ),
                            child: AppProductImage(
                              url: images[index],
                              label: product.name,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
                const SizedBox(height: AppSpacing.md),
                Wrap(
                  spacing: 20,
                  runSpacing: 8,
                  children: [
                    if (product.ocopStars > 0)
                      Text(
                        '${product.ocopStars} SAO OCOP',
                        style: const TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.bold,
                          color: AppColors.brandBrown,
                        ),
                      ),
                    Text(
                      product.availabilityLabel,
                      style: const TextStyle(
                        fontSize: 13,
                        color: AppColors.success,
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                  ],
                ),
                if (product.certificateNumber.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: SelectableText(
                      'Mã chứng nhận OCOP: ${product.certificateNumber}',
                    ),
                  ),
                const SizedBox(height: AppSpacing.xs),
                Text(
                  product.name,
                  style: Theme.of(context).textTheme.headlineMedium,
                ),
                if (variant?.originalPrice != null &&
                    variant!.originalPrice!.compareTo(variant.price) > 0)
                  Text(
                    variant.originalPrice!.format(),
                    style: const TextStyle(
                      decoration: TextDecoration.lineThrough,
                      color: AppColors.textMuted,
                    ),
                  ),
                const SizedBox(height: AppSpacing.xs),
                Text(
                  product.variants.isEmpty
                      ? 'Chưa công bố giá'
                      : (variant?.price ?? product.price).format(),
                  style: TextStyle(
                    fontFamily: GoogleFonts.playfairDisplay().fontFamily,
                    fontSize: 24,
                    color: AppColors.brickRed,
                    fontWeight: FontWeight.bold,
                    fontFeatures: const [FontFeature.liningFigures()],
                  ),
                ),
                const SizedBox(height: AppSpacing.md),
                HeritageFrame(
                  level: HeritageFrameLevel.functional,
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        product.variants.length > 1
                            ? 'Chọn quy cách'
                            : 'Quy cách',
                        style: Theme.of(context).textTheme.titleMedium,
                      ),
                      const SizedBox(height: 8),
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: product.variants
                            .map(
                              (option) => ChoiceChip(
                                label: Text(
                                  '${option.name} · ${option.stockKnown ? (option.stock > 0 ? option.price.format() : 'Hết hàng') : 'Đang cập nhật tồn kho'}',
                                ),
                                selected: variant?.id == option.id,
                                onSelected:
                                    option.stock < 1 || cartState.pending
                                    ? null
                                    : (_) => setState(
                                        () => _chosenVariant = option,
                                      ),
                              ),
                            )
                            .toList(),
                      ),
                      if (product.variants.isEmpty)
                        const Text('Chưa có quy cách khả dụng.'),
                      const SizedBox(height: 12),
                      if (variant != null) ...[
                        SelectableText('SKU: ${variant.sku}'),
                        if (variant.weightGrams != null)
                          Text('Khối lượng: ${variant.weightGrams}g'),
                      ],
                      const Text(
                        'Giỏ hàng không giữ tồn hoặc cố định giá.',
                        style: TextStyle(
                          fontSize: 13,
                          color: AppColors.textMuted,
                        ),
                      ),
                      const SizedBox(height: AppSpacing.md),
                      Row(
                        children: [
                          const Expanded(
                            child: Text(
                              'Số lượng',
                              style: TextStyle(fontWeight: FontWeight.w600),
                            ),
                          ),
                          IconButton(
                            tooltip: 'Giảm số lượng',
                            onPressed: quantity > 1 && !cartState.pending
                                ? () => setState(() => _quantity = quantity - 1)
                                : null,
                            icon: const Icon(Icons.remove),
                            constraints: const BoxConstraints.tightFor(
                              width: 48,
                              height: 48,
                            ),
                          ),
                          SizedBox(
                            width: 40,
                            child: Text(
                              '$quantity',
                              textAlign: TextAlign.center,
                            ),
                          ),
                          IconButton(
                            tooltip: 'Tăng số lượng',
                            onPressed:
                                quantity < remaining && !cartState.pending
                                ? () => setState(() => _quantity = quantity + 1)
                                : null,
                            icon: const Icon(Icons.add),
                            constraints: const BoxConstraints.tightFor(
                              width: 48,
                              height: 48,
                            ),
                          ),
                        ],
                      ),
                      if (note != null)
                        Text(
                          note,
                          style: const TextStyle(
                            fontSize: 13,
                            color: AppColors.textMuted,
                          ),
                        ),
                    ],
                  ),
                ),
                const SizedBox(height: AppSpacing.lg),
                const HeritageSectionHeader(
                  kicker: 'Gói Huế',
                  title: 'Câu chuyện sản phẩm',
                ),
                const SizedBox(height: AppSpacing.xs),
                Text(product.description),
                if (product.story.isNotEmpty) ...[
                  const SizedBox(height: AppSpacing.sm),
                  Text(product.story),
                ],
                const SizedBox(height: 28),
                const HeritageSectionHeader(title: 'Thông tin thực phẩm'),
                const SizedBox(height: 12),
                const Text(
                  'Thông tin đang được cập nhật. Chưa có dữ liệu thành phần, cảnh báo dị ứng và hướng dẫn bảo quản. Vui lòng kiểm tra nhãn trên bao bì hoặc tra cứu lô hàng trước khi sử dụng.',
                ),
                if (AppFeatures.current.enabled(AppFeature.trace))
                  TextButton(
                    onPressed: () => context.push(AppRoutes.trace),
                    child: const Text('Tra cứu lô hàng'),
                  ),
                if (AppFeatures.current.enabled(AppFeature.reviews))
                  BlocProvider(
                    key: ValueKey('reviews:${product.id}'),
                    create: (_) => ReviewsCubit(
                      context.read<ReviewsRepository>(),
                      product.id,
                    )..load(),
                    child: ProductReviewsSection(product: product),
                  ),
                RecommendationRail(
                  placement: RecommendationPlacement.productDetail,
                  productId: product.id,
                ),
              ],
            );
          },
        ),
      ),
      // Part of the layout, so messages appear above it and never cover it.
      bottomNavigationBar: FutureBuilder<Product>(
        future: _future,
        builder: (context, snapshot) {
          final product = snapshot.connectionState == ConnectionState.done
              ? snapshot.data
              : null;
          final variant = product == null ? null : _variantOf(product);
          final remaining = _remaining(cartState, variant);
          final int quantity = min(_quantity, max(1, remaining));
          final full = variant != null && remaining == 0;
          final allowed = context.watch<AuthCubit>().state.canPurchase;
          return Container(
            decoration: const BoxDecoration(
              color: AppColors.ivory,
              border: Border(top: BorderSide(color: AppColors.border)),
            ),
            child: SafeArea(
              top: false,
              minimum: const EdgeInsets.symmetric(
                horizontal: AppSpacing.md,
                vertical: AppSpacing.sm,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const PurchaseAccessBanner(),
                  if (variant != null && !full)
                    Padding(
                      padding: const EdgeInsets.only(bottom: AppSpacing.xs),
                      child: Row(
                        children: [
                          Expanded(
                            child: Text('Tạm tính ($quantity sản phẩm)'),
                          ),
                          Text(
                            variant.price.times(quantity).format(),
                            style: const TextStyle(
                              color: AppColors.brickRed,
                              fontWeight: FontWeight.bold,
                            ),
                          ),
                        ],
                      ),
                    ),
                  AppPrimaryButton(
                    label: full
                        ? 'Xem giỏ hàng'
                        : product == null || variant != null
                        ? 'Thêm vào giỏ'
                        : product.availabilityLabel,
                    loading: cartState.pending,
                    icon: Icons.shopping_bag_outlined,
                    onPressed: full
                        ? () => context.go(AppRoutes.cart)
                        : !allowed ||
                              product == null ||
                              variant == null ||
                              !product.inStock
                        ? null
                        : () => _addToCart(product, variant, quantity),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    ),
  );
}
