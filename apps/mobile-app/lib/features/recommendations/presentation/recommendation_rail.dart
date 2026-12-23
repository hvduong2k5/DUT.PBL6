import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:google_fonts/google_fonts.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_product_image.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_section_header.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';

/// Optional suggestions: nothing is shown while loading, on failure or when
/// the service has no answer, so the host page never depends on them.
class RecommendationRail extends StatelessWidget {
  const RecommendationRail({
    super.key,
    required this.placement,
    this.productId,
    this.skuCodes = const [],
  });
  final RecommendationPlacement placement;
  final String? productId;
  final List<String> skuCodes;

  @override
  Widget build(BuildContext context) {
    if (!AppFeatures.current.enabled(AppFeature.recommendations)) {
      return const SizedBox.shrink();
    }
    final auth = context.watch<AuthCubit>().state;
    if (auth.pending ||
        placement == RecommendationPlacement.cart && skuCodes.isEmpty) {
      return const SizedBox.shrink();
    }
    // A new key reloads the rail: answers depend on the customer and context.
    return _Rail(
      key: ValueKey([auth.user?.id, productId, ...skuCodes].join('|')),
      host: this,
    );
  }
}

class _Rail extends StatefulWidget {
  const _Rail({super.key, required this.host});
  final RecommendationRail host;
  @override
  State<_Rail> createState() => _RailState();
}

class _RailState extends State<_Rail> with AutomaticKeepAliveClientMixin {
  late final Future<List<RecommendedProduct>> _items = context
      .read<RecommendationsRepository>()
      .list(
        widget.host.placement,
        productId: widget.host.productId,
        skuCodes: widget.host.skuCodes,
      );

  // Scrolling away and back must not call the service again.
  @override
  bool get wantKeepAlive => true;

  @override
  Widget build(BuildContext context) {
    super.build(context);
    return FutureBuilder<List<RecommendedProduct>>(
      future: _items,
      builder: (context, snapshot) {
        final items = snapshot.data ?? const [];
        if (items.isEmpty) return const SizedBox.shrink();
        return Padding(
          padding: const EdgeInsets.symmetric(vertical: 28),
          child: Column(
            children: [
              HeritageSectionHeader(
                title: switch (widget.host.placement) {
                  RecommendationPlacement.home => 'Gợi ý cho bạn',
                  RecommendationPlacement.productDetail => 'Sản phẩm tương tự',
                  RecommendationPlacement.cart => 'Gợi ý thêm cho bạn',
                },
              ),
              const SizedBox(height: 16),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: IntrinsicHeight(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      for (final item in items)
                        Padding(
                          padding: const EdgeInsets.only(right: 12),
                          child: _RailCard(item: item),
                        ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

class _RailCard extends StatelessWidget {
  const _RailCard({required this.item});
  final RecommendedProduct item;

  @override
  Widget build(BuildContext context) => SizedBox(
    width: 164,
    child: InkWell(
      key: Key('recommendation-${item.id}'),
      onTap: () => context.push('/product/${Uri.encodeComponent(item.id)}'),
      child: HeritageFrame(
        level: HeritageFrameLevel.card,
        padding: const EdgeInsets.all(10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              height: 128,
              width: double.infinity,
              child: AppProductImage(url: item.imageUrl, label: item.name),
            ),
            const SizedBox(height: 8),
            Text(
              item.name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(
                context,
              ).textTheme.titleMedium?.copyWith(fontSize: 14),
            ),
            const SizedBox(height: 4),
            Text(
              item.price.format(),
              style: GoogleFonts.playfairDisplay(
                color: AppColors.brickRed,
                fontSize: 16,
                fontWeight: FontWeight.w700,
                fontFeatures: const [FontFeature.liningFigures()],
              ),
            ),
          ],
        ),
      ),
    ),
  );
}
