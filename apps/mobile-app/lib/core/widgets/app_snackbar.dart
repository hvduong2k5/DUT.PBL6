import 'package:flutter/material.dart';
import 'package:mobile_app/core/theme/app_colors.dart';

typedef AppSnackBarAction = ({String label, VoidCallback onPressed});

abstract final class AppSnackBar {
  static void success(
    BuildContext context,
    String message, {
    AppSnackBarAction? action,
  }) => _show(
    context,
    message,
    AppColors.success,
    Icons.check_circle_outline,
    action,
  );
  static void error(
    BuildContext context,
    String message, {
    AppSnackBarAction? action,
  }) =>
      _show(context, message, AppColors.brickRed, Icons.error_outline, action);
  static void info(BuildContext context, String message) =>
      _show(context, message, AppColors.brandBrown, Icons.info_outline, null);
  static void _show(
    BuildContext context,
    String message,
    Color color,
    IconData icon,
    AppSnackBarAction? action,
  ) => (ScaffoldMessenger.of(context)..hideCurrentSnackBar()).showSnackBar(
    SnackBar(
      // Flutter keeps a snackbar with an action open until it is tapped.
      persist: false,
      action: action == null
          ? null
          : SnackBarAction(
              label: action.label,
              textColor: const Color(0xFFFCF9F4),
              onPressed: action.onPressed,
            ),
      behavior: SnackBarBehavior.floating,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.all(Radius.circular(2)),
      ),
      backgroundColor: color,
      content: Row(
        children: [
          Icon(icon, color: const Color(0xFFFCF9F4)),
          const SizedBox(width: 8),
          Expanded(child: Text(message)),
        ],
      ),
    ),
  );
}
