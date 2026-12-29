import 'package:flutter/material.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/theme/app_radius.dart';
import 'package:mobile_app/core/theme/app_spacing.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';

/// One card per payment method; exactly one is chosen.
class PaymentMethodOptions extends StatelessWidget {
  const PaymentMethodOptions({
    super.key,
    required this.selected,
    required this.onChanged,
  });
  final PaymentMethod selected;

  /// Null while a request is running.
  final ValueChanged<PaymentMethod>? onChanged;

  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (final method in PaymentMethod.values)
        Card(
          color: method == selected ? AppColors.softYellow : AppColors.surface,
          child: Semantics(
            inMutuallyExclusiveGroup: true,
            checked: method == selected,
            child: InkWell(
              onTap: onChanged == null ? null : () => onChanged!(method),
              borderRadius: BorderRadius.circular(AppRadius.large),
              child: ConstrainedBox(
                constraints: const BoxConstraints(minHeight: 56),
                child: Row(
                  children: [
                    const SizedBox(width: AppSpacing.sm),
                    Icon(
                      method == selected
                          ? Icons.radio_button_checked
                          : Icons.radio_button_off,
                      color: method == selected
                          ? AppColors.honeyGold
                          : AppColors.textMuted,
                    ),
                    const SizedBox(width: AppSpacing.sm),
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Text(method.label),
                      ),
                    ),
                    const SizedBox(width: AppSpacing.sm),
                  ],
                ),
              ),
            ),
          ),
        ),
    ],
  );
}
