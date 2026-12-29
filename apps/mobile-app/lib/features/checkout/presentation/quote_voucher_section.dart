import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_text_field.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';

/// Entry of a voucher code; only a server quote says whether it applies.
class QuoteVoucherSection extends StatelessWidget {
  const QuoteVoucherSection({
    super.key,
    required this.state,
    required this.controller,
    required this.guest,
    required this.onApply,
    required this.onRemove,
  });
  final MvpQuoteState state;
  final TextEditingController controller;
  final bool guest;
  final VoidCallback onApply, onRemove;

  @override
  Widget build(BuildContext context) {
    if (state.paymentMethod != PaymentMethod.vietqr) {
      final code = state.voucherCode;
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('Ưu đãi', style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 8),
          Text(
            'Mã ưu đãi chỉ dùng được khi chuyển khoản VietQR.'
            '${code == null ? '' : ' Chọn lại VietQR để dùng mã $code.'}',
          ),
        ],
      );
    }
    final pending = state.status == MvpQuoteStatus.quoting;
    final applied = state.quote?.voucherCode;
    final failure = state.voucherFailure;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text('Ưu đãi', style: Theme.of(context).textTheme.titleLarge),
        const SizedBox(height: 12),
        AppTextField(
          controller: controller,
          label: 'Mã ưu đãi',
          enabled: !pending && applied == null,
          textInputAction: TextInputAction.done,
          onSubmitted: (_) => onApply(),
        ),
        if (failure != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Semantics(
              liveRegion: true,
              child: Text(
                failure.message,
                style: const TextStyle(color: AppColors.darkRed),
              ),
            ),
          )
        else if (state.voucherCode case final code?)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Semantics(
              liveRegion: true,
              child: Text(
                applied == null
                    ? 'Mã $code sẽ được tính trong báo giá tiếp theo.'
                    : 'Đã áp dụng mã $code.',
                style: applied == null
                    ? null
                    : const TextStyle(color: AppColors.success),
              ),
            ),
          ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            if (applied == null)
              OutlinedButton(
                onPressed: pending ? null : onApply,
                child: const Text('Áp mã'),
              ),
            if (state.voucherCode != null || failure != null)
              TextButton(
                onPressed: pending ? null : onRemove,
                child: const Text('Gỡ mã'),
              ),
            if (guest && failure?.code == 'INVALID_VOUCHER_INPUT')
              TextButton(
                onPressed: () => context.push(
                  authLocation(AppRoutes.login, AppRoutes.quoteReview),
                ),
                child: const Text('Đăng nhập để dùng mã'),
              ),
          ],
        ),
      ],
    );
  }
}
