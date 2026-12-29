import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/app_text_field.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/auth/domain/auth_validation.dart';
import 'auth_cubit.dart';
import 'password_checklist.dart';

/// `/settings/password`, as on the web storefront.
class IdentityPasswordPage extends StatefulWidget {
  const IdentityPasswordPage({super.key});
  @override
  State<IdentityPasswordPage> createState() => _IdentityPasswordPageState();
}

class _IdentityPasswordPageState extends State<IdentityPasswordPage> {
  final _current = TextEditingController(),
      _next = TextEditingController(),
      _confirm = TextEditingController();
  bool _pending = false, _done = false;
  String? _message, _currentError, _nextError, _confirmError;
  @override
  void dispose() {
    for (final c in [_current, _next, _confirm]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _submit() async {
    if (_pending) return;
    setState(() {
      _message = null;
      _currentError = _current.text.isEmpty
          ? 'Vui lòng nhập mật khẩu hiện tại.'
          : null;
      _nextError = AuthValidation.password(_next.text)
          ? null
          : 'Mật khẩu mới chưa đáp ứng đầy đủ điều kiện.';
      _confirmError = _confirm.text == _next.text
          ? null
          : 'Mật khẩu xác nhận chưa trùng khớp.';
      _pending =
          _currentError == null && _nextError == null && _confirmError == null;
    });
    if (!_pending) {
      setState(() => _message = 'Vui lòng kiểm tra lại các ô được đánh dấu.');
      return;
    }
    try {
      await context.read<AuthCubit>().changePassword(_current.text, _next.text);
      if (!mounted) return;
      _current.clear();
      _next.clear();
      _confirm.clear();
      setState(() {
        _done = true;
        _message = 'Mật khẩu đã được cập nhật thành công.';
      });
    } catch (error) {
      if (mounted) {
        final failure = error is ApiException ? error.failure : null;
        setState(() {
          _message =
              failure?.message ??
              'Chưa thể cập nhật mật khẩu. Vui lòng thử lại.';
          _currentError = failure?.fieldErrors['currentPassword'];
          _nextError = failure?.fieldErrors['newPassword'];
        });
      }
    } finally {
      if (mounted) setState(() => _pending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final notice = _message == null
        ? null
        : Semantics(
            liveRegion: true,
            child: Text(
              _message!,
              style: TextStyle(
                color: _done ? AppColors.success : AppColors.darkRed,
              ),
            ),
          );
    return Scaffold(
      appBar: const AppMobileHeader(title: 'Đổi mật khẩu', showBack: true),
      body: HeritageSurface(
        child: !context.read<AuthCubit>().canChangePassword
            ? const AppEmptyView(
                title: 'Chưa thể đổi mật khẩu',
                message:
                    'Cách đăng nhập này chưa hỗ trợ đổi mật khẩu trong ứng dụng.',
              )
            : SafeArea(
                child: ListView(
                  padding: const EdgeInsets.all(24),
                  children: [
                    if (_done) ...[
                      ?notice,
                      const SizedBox(height: 24),
                      AppPrimaryButton(
                        label: 'Về tài khoản',
                        onPressed: () => context.go(AppRoutes.account),
                      ),
                    ] else ...[
                      const SizedBox(height: 16),
                      AppTextField(
                        controller: _current,
                        label: 'Mật khẩu hiện tại',
                        errorText: _currentError,
                        obscureText: true,
                        enabled: !_pending,
                        textInputAction: TextInputAction.next,
                        autofillHints: const [AutofillHints.password],
                      ),
                      const SizedBox(height: 12),
                      AppTextField(
                        controller: _next,
                        label: 'Mật khẩu mới',
                        errorText: _nextError,
                        obscureText: true,
                        enabled: !_pending,
                        onChanged: (_) => setState(() {}),
                        textInputAction: TextInputAction.next,
                        autofillHints: const [AutofillHints.newPassword],
                      ),
                      PasswordChecklist(password: _next.text),
                      const SizedBox(height: 12),
                      AppTextField(
                        controller: _confirm,
                        label: 'Xác nhận mật khẩu mới',
                        errorText: _confirmError,
                        obscureText: true,
                        enabled: !_pending,
                        textInputAction: TextInputAction.done,
                        onSubmitted: (_) => _submit(),
                      ),
                      if (notice != null) ...[
                        const SizedBox(height: 16),
                        notice,
                      ],
                      const SizedBox(height: 24),
                      AppPrimaryButton(
                        label: 'Cập nhật mật khẩu',
                        loading: _pending,
                        onPressed: _submit,
                      ),
                    ],
                  ],
                ),
              ),
      ),
    );
  }
}
