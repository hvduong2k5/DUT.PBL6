import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_product_image.dart';
import 'package:mobile_app/core/widgets/app_snackbar.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';

class AiChatProductCard extends StatefulWidget {
  const AiChatProductCard({super.key, required this.card});
  final AiProductCard card;
  @override
  State<AiChatProductCard> createState() => _AiChatProductCardState();
}

class _AiChatProductCardState extends State<AiChatProductCard> {
  bool _adding = false, _rated = false;

  /// Feedback is optional; a failure must never disturb the customer.
  void _feedback(AiFeedback signal) => context
      .read<AiChatRepository>()
      .feedback(widget.card.id, signal)
      .ignore();

  Future<void> _addToCart() async {
    final cart = context.read<CartCubit>();
    final catalog = context.read<CatalogRepository>();
    setState(() => _adding = true);
    var added = false;
    try {
      // The cart needs current catalog data, not the snapshot in the chat.
      final product = await catalog.product(widget.card.id);
      final variant = product.variants
          .where((variant) => variant.sku == widget.card.sku)
          .firstOrNull;
      added = variant != null && await cart.add(product, variant);
    } catch (_) {
      // Reported below together with a refused cart change.
    }
    if (!mounted) return;
    setState(() => _adding = false);
    if (added) {
      AppSnackBar.success(context, 'Đã thêm vào giỏ hàng');
    } else {
      AppSnackBar.error(context, 'Chưa thể thêm sản phẩm. Vui lòng thử lại.');
    }
  }

  @override
  Widget build(BuildContext context) {
    final card = widget.card;
    final soldOut = card.stock == 0;
    return HeritageFrame(
      level: HeritageFrameLevel.card,
      padding: const EdgeInsets.all(12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox.square(
                dimension: 64,
                child: AppProductImage(url: card.imageUrl, label: card.name),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      card.name,
                      style: const TextStyle(fontWeight: FontWeight.w700),
                    ),
                    if (card.description.isNotEmpty)
                      Text(
                        card.description,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 13),
                      ),
                    if (card.price != null)
                      Text(
                        card.price!.format(),
                        style: const TextStyle(
                          color: AppColors.brickRed,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    if (card.stock != null)
                      Text(
                        soldOut ? 'Tạm hết hàng' : 'Còn ${card.stock} sản phẩm',
                        style: const TextStyle(
                          fontSize: 13,
                          color: AppColors.textMuted,
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
          Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              TextButton(
                onPressed:
                    _adding ||
                        soldOut ||
                        card.sku.isEmpty ||
                        !context.watch<AuthCubit>().state.canPurchase
                    ? null
                    : _addToCart,
                child: Text(_adding ? 'Đang thêm…' : 'Thêm vào giỏ'),
              ),
              TextButton(
                onPressed: () {
                  _feedback(AiFeedback.clicked);
                  context.push('/product/${Uri.encodeComponent(card.id)}');
                },
                child: const Text('Xem chi tiết'),
              ),
              if (_rated)
                const Text(
                  'Đã ghi nhận',
                  style: TextStyle(fontSize: 13, color: AppColors.textMuted),
                )
              else
                for (final (signal, icon, label) in const [
                  (
                    AiFeedback.helpful,
                    Icons.thumb_up_outlined,
                    'Gợi ý hữu ích',
                  ),
                  (
                    AiFeedback.notHelpful,
                    Icons.thumb_down_outlined,
                    'Gợi ý chưa hữu ích',
                  ),
                ])
                  IconButton(
                    tooltip: label,
                    iconSize: 20,
                    onPressed: () {
                      _feedback(signal);
                      setState(() => _rated = true);
                    },
                    icon: Icon(icon),
                  ),
            ],
          ),
        ],
      ),
    );
  }
}
