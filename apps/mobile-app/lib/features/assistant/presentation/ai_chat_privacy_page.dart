import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';

class AiChatPrivacyPage extends StatelessWidget {
  const AiChatPrivacyPage({super.key, required this.repository});
  final AiChatRepository repository;

  @override
  Widget build(BuildContext context) {
    final signedIn = context.watch<AuthCubit>().state.user != null;
    return Scaffold(
      appBar: AppMobileHeader(
        title: 'Quyền riêng tư',
        showBack: true,
        onBack: () => Navigator.of(context).pop(),
      ),
      body: HeritageSurface(
        child: ListView(
          padding: const EdgeInsets.all(20),
          children: [
            Text(
              'Quyền riêng tư của bạn',
              style: Theme.of(context).textTheme.headlineMedium,
            ),
            const SizedBox(height: 12),
            const Text(
              'Gói Huế cần xử lý nội dung bạn gửi để tư vấn. Đừng chia sẻ mật khẩu hoặc thông tin thanh toán trong chat. Trợ lý chỉ tư vấn, không tự đặt hàng.',
            ),
            const SizedBox(height: 12),
            const Text(
              'Cuộc trò chuyện được giữ tối đa 30 ngày với khách đã đăng nhập và 15 ngày với khách vãng lai để trợ lý nhớ ngữ cảnh khi bạn quay lại.',
            ),
            const SizedBox(height: 20),
            if (signedIn)
              _HistoryConsent(repository: repository)
            else ...[
              const Text(
                'Bạn đang trò chuyện với tư cách khách. Đăng nhập để lưu lịch sử trò chuyện và tra cứu đơn hàng của bạn.',
              ),
              TextButton(
                onPressed: () {
                  final router = GoRouter.of(context);
                  Navigator.of(context).pop();
                  router.push(
                    authLocation(AppRoutes.login, AppRoutes.assistant),
                  );
                },
                child: const Text('Đăng nhập'),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _HistoryConsent extends StatefulWidget {
  const _HistoryConsent({required this.repository});
  final AiChatRepository repository;
  @override
  State<_HistoryConsent> createState() => _HistoryConsentState();
}

class _HistoryConsentState extends State<_HistoryConsent> {
  /// Last value the service confirmed; null until it answers.
  bool? _value;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _run(widget.repository.historyUse);
  }

  Future<void> _run(Future<bool> Function() request) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    bool? value;
    try {
      value = await request();
    } catch (_) {
      // The switch stays at the last confirmed value.
    }
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (value == null) {
        _error = 'Chưa cập nhật được trạng thái lưu lịch sử.';
      } else {
        _value = value;
      }
    });
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      if (_value case final value?)
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: const Text('Lưu lịch sử trò chuyện'),
          subtitle: Text(
            value
                ? 'Đang bật: tin nhắn được lưu để bạn tiếp tục cuộc trò chuyện lần sau.'
                : 'Đang tắt: tin nhắn không được lưu. Bạn vẫn trò chuyện bình thường.',
          ),
          value: value,
          onChanged: _busy
              ? null
              : (next) => _run(() => widget.repository.setHistoryUse(next)),
        )
      else if (_busy)
        const Text('Đang tải trạng thái lưu lịch sử…'),
      if (_error != null) ...[
        Text(_error!, style: const TextStyle(color: AppColors.darkRed)),
        if (_value == null)
          TextButton(
            onPressed: () => _run(widget.repository.historyUse),
            child: const Text('Thử lại'),
          ),
      ],
    ],
  );
}
