import 'package:flutter/material.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/features/auth/presentation/customer_capability_gate.dart';

class CustomerAccountGate extends StatelessWidget {
  const CustomerAccountGate({
    super.key,
    required this.returnLocation,
    required this.child,
    this.allowGuest = false,
    this.capability,
    this.requireB2b = false,
    this.signedInOnly = false,
  });
  final String returnLocation;
  final Widget child;

  /// Visitors reach the page too. An account still needs its capability.
  final bool allowGuest;
  final String? capability;
  final bool requireB2b;

  /// For what every account may do, whatever its customer capabilities.
  final bool signedInOnly;
  @override
  Widget build(BuildContext context) => BlocBuilder<AuthCubit, AuthState>(
    builder: (context, state) => state.status == AuthStatus.restoring
        ? const Scaffold(body: HeritageSurface(child: AppLoadingView()))
        : state.sessionRestoreFailed
        ? Scaffold(
            appBar: const AppMobileHeader(
              title: 'Phiên tài khoản',
              showBack: true,
            ),
            body: HeritageSurface(
              child: AppErrorView(
                message: state.message!,
                onRetry: context.read<AuthCubit>().restore,
                action: TextButton(
                  onPressed: () =>
                      context.go(authLocation(AppRoutes.login, returnLocation)),
                  child: const Text('Đăng nhập lại'),
                ),
              ),
            ),
          )
        : state.status == AuthStatus.authenticated && signedInOnly
        ? child
        : state.status == AuthStatus.authenticated
        ? CustomerCapabilityGate(
            requireB2b: requireB2b,
            capability:
                capability ??
                switch (Uri.parse(returnLocation).path) {
                  AppRoutes.loyalty => 'LOYALTY_VIEW',
                  AppRoutes.orders => 'ORDER_HISTORY_VIEW',
                  AppRoutes.addresses ||
                  AppRoutes.addressForm => 'ADDRESS_MANAGE',
                  _ => 'PROFILE_MANAGE',
                },
            child: child,
          )
        : allowGuest
        ? child
        : Scaffold(
            appBar: const AppMobileHeader(
              title: 'Tài khoản Tri Kỷ',
              showBack: true,
            ),
            body: HeritageSurface(
              child: AppEmptyView(
                title: 'Đăng nhập để tiếp tục',
                message:
                    'Thông tin tài khoản của bạn được bảo vệ trong phiên đăng nhập.',
                action: AppPrimaryButton(
                  label: 'Đăng nhập',
                  onPressed: () =>
                      context.go(authLocation(AppRoutes.login, returnLocation)),
                ),
              ),
            ),
          ),
  );
}
