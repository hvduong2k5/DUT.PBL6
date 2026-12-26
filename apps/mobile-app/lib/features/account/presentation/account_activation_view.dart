import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';

/// The services keep a new account closed until its profile has a phone number.
class AccountActivationView extends StatelessWidget {
  const AccountActivationView({super.key});
  @override
  Widget build(BuildContext context) => AppEmptyView(
    title: 'Hoàn thiện hồ sơ để mua hàng',
    message:
        'Tài khoản đang chờ kích hoạt. Hãy lưu số điện thoại hợp lệ trong hồ sơ để mở giỏ hàng, đơn hàng và địa chỉ.',
    icon: Icons.person_outline,
    action: AppPrimaryButton(
      label: 'Đến hồ sơ cá nhân',
      onPressed: () => context.push(AppRoutes.profile),
    ),
  );
}
