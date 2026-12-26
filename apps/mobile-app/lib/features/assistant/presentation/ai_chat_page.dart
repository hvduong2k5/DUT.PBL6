import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/config/app_config.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_cubit.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_privacy_page.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_product_card.dart';
import 'package:mobile_app/features/auth/presentation/auth_cubit.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';

const _starters = [
  ('Quà biếu dưới 500.000 đ', 'Tìm quà biếu dưới 500.000 đ'),
  ('Mè xửng dưới 70.000 đ', 'Gợi ý mè xửng dưới 70.000 đ'),
  ('Tư vấn trà sen', 'Tư vấn trà sen giúp tôi.'),
  ('Hỏi phí giao hàng', 'Phí giao hàng là bao nhiêu?'),
];

class AiChatPage extends StatefulWidget {
  const AiChatPage({super.key});
  @override
  State<AiChatPage> createState() => _AiChatPageState();
}

class _AiChatPageState extends State<AiChatPage> {
  final _input = TextEditingController();

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _send() {
    final text = _input.text;
    _input.clear();
    context.read<AiChatCubit>().send(text);
  }

  void _openPrivacy() {
    final repository = context.read<AiChatRepository>();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => AiChatPrivacyPage(repository: repository),
      ),
    );
  }

  @override
  Widget build(BuildContext context) => BlocBuilder<AiChatCubit, AiChatState>(
    builder: (context, state) => Scaffold(
      appBar: AppMobileHeader(
        title: 'Trợ lý Gói Huế',
        showBack: true,
        actions: [
          PopupMenuButton<VoidCallback>(
            tooltip: 'Mở menu trợ lý',
            onSelected: (action) => action(),
            itemBuilder: (_) => [
              PopupMenuItem(
                value: _openPrivacy,
                child: const Text('Quyền riêng tư & lưu lịch sử'),
              ),
              PopupMenuItem(
                value: context.read<AiChatCubit>().startOver,
                enabled: !state.sending && !state.loading,
                child: const Text('Xóa cuộc trò chuyện trên thiết bị này'),
              ),
            ],
          ),
        ],
      ),
      body: HeritageSurface(
        child: SafeArea(
          child: Column(
            children: [
              Expanded(child: _Conversation(state: state)),
              const Padding(
                padding: EdgeInsets.symmetric(horizontal: 16, vertical: 4),
                child: Text(
                  'Không gửi mật khẩu hay thông tin thanh toán trong chat.',
                  textAlign: TextAlign.center,
                  style: TextStyle(fontSize: 12, color: AppColors.textMuted),
                ),
              ),
              _Composer(
                controller: _input,
                enabled:
                    !state.loading && !state.sending && state.error == null,
                onSend: _send,
              ),
            ],
          ),
        ),
      ),
    ),
  );
}

class _Conversation extends StatelessWidget {
  const _Conversation({required this.state});
  final AiChatState state;

  @override
  Widget build(BuildContext context) {
    final cubit = context.read<AiChatCubit>();
    if (state.loading) return const AppLoadingView();
    if (state.error != null) {
      return AppErrorView(message: state.error!, onRetry: cubit.open);
    }
    if (state.messages.isEmpty) return _Welcome(onAsk: cubit.send);
    final messages = state.messages;
    // Reversed so the newest text stays in view while it streams in.
    return ListView.builder(
      reverse: true,
      padding: const EdgeInsets.all(16),
      itemCount: messages.length,
      itemBuilder: (context, index) {
        final message = messages[messages.length - 1 - index];
        return Padding(
          padding: const EdgeInsets.only(bottom: 14),
          child: message.role == AiChatRole.user
              ? _Bubble(text: message.text, mine: true)
              : _Answer(message: message, latest: index == 0),
        );
      },
    );
  }
}

class _Welcome extends StatelessWidget {
  const _Welcome({required this.onAsk});
  final ValueChanged<String> onAsk;

  @override
  Widget build(BuildContext context) => ListView(
    padding: const EdgeInsets.all(16),
    children: [
      if (AppConfig.dataSourceMode == DataSourceMode.mock)
        const Padding(
          padding: EdgeInsets.only(bottom: 12),
          child: Text(
            'Thử nghiệm local: câu trả lời soạn sẵn từ dữ liệu mẫu, chưa gọi AI.',
            style: TextStyle(color: AppColors.textMuted),
          ),
        ),
      const _Bubble(
        text:
            'Chào bạn! Bạn muốn tìm món gì, hay chọn quà trong khoảng bao nhiêu tiền? Mình sẽ kiểm tra giá và hàng còn sẵn cho bạn.',
      ),
      const SizedBox(height: 16),
      Wrap(
        spacing: 8,
        runSpacing: 4,
        children: [
          for (final (label, question) in _starters)
            ActionChip(label: Text(label), onPressed: () => onAsk(question)),
        ],
      ),
    ],
  );
}

class _Bubble extends StatelessWidget {
  const _Bubble({required this.text, this.mine = false});
  final String text;
  final bool mine;

  @override
  Widget build(BuildContext context) => Align(
    alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
    child: FractionallySizedBox(
      widthFactor: .86,
      alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
      child: Align(
        alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
          decoration: BoxDecoration(
            color: mine ? AppColors.brickRed : AppColors.ivory,
            border: Border.all(
              color: mine ? AppColors.brickRed : AppColors.border,
            ),
            borderRadius: BorderRadius.circular(4),
          ),
          child: Text(
            text,
            style: TextStyle(color: mine ? AppColors.ivory : null),
          ),
        ),
      ),
    ),
  );
}

class _Answer extends StatelessWidget {
  const _Answer({required this.message, required this.latest});
  final AiChatMessage message;
  final bool latest;

  @override
  Widget build(BuildContext context) {
    final interrupted = message.status == AiMessageStatus.interrupted;
    return Semantics(
      // Announce finished answers only, not every streamed word.
      liveRegion:
          latest &&
          (interrupted || message.status == AiMessageStatus.completed),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (message.status == AiMessageStatus.waiting)
            const _Bubble(text: 'Trợ lý đang trả lời…')
          else if (message.text.isNotEmpty)
            _Bubble(text: message.text.trim()),
          for (final card in message.cards)
            Padding(
              padding: const EdgeInsets.only(top: 10),
              child: AiChatProductCard(key: ValueKey(card.id), card: card),
            ),
          if (message.cards.isNotEmpty)
            const Padding(
              padding: EdgeInsets.only(top: 6),
              child: Text(
                'Giá và tồn kho được kiểm tra lại khi đặt hàng.',
                style: TextStyle(fontSize: 12, color: AppColors.textMuted),
              ),
            ),
          if (message.citations.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                'Nguồn tham khảo: ${message.citations.join(' · ')}',
                style: const TextStyle(
                  fontSize: 12,
                  color: AppColors.textMuted,
                ),
              ),
            ),
          if (message.error != null)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                message.error!,
                style: const TextStyle(color: AppColors.darkRed),
              ),
            ),
          Wrap(
            spacing: 8,
            children: [
              if (interrupted && latest)
                TextButton(
                  onPressed: context.read<AiChatCubit>().retry,
                  child: const Text('Thử lại'),
                ),
              // A signed-in customer whose session the assistant refused is
              // answered as a visitor; their orders are one tap away.
              if (message.needsLogin &&
                  context.watch<AuthCubit>().state.user != null)
                TextButton(
                  onPressed: () => context.push(AppRoutes.orders),
                  child: const Text('Xem đơn hàng của bạn'),
                )
              else if (message.needsLogin)
                TextButton(
                  onPressed: () => context.push(
                    authLocation(AppRoutes.login, AppRoutes.assistant),
                  ),
                  child: const Text('Đăng nhập'),
                ),
              if (message.suggestCatalog)
                TextButton(
                  onPressed: () => context.push(AppRoutes.catalog),
                  child: const Text('Xem danh mục sản phẩm'),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.enabled,
    required this.onSend,
  });
  final TextEditingController controller;
  final bool enabled;
  final VoidCallback onSend;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 4, 8, 12),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Expanded(
          child: TextField(
            controller: controller,
            minLines: 1,
            maxLines: 4,
            maxLength: 2000,
            decoration: const InputDecoration(
              hintText: 'Nhắn Gói Huế điều bạn cần…',
              hintMaxLines: 1,
              counterText: '',
            ),
          ),
        ),
        ValueListenableBuilder(
          valueListenable: controller,
          builder: (_, value, _) => IconButton(
            tooltip: 'Gửi tin nhắn',
            color: AppColors.brickRed,
            onPressed: enabled && value.text.trim().isNotEmpty ? onSend : null,
            icon: const Icon(Icons.send_outlined),
          ),
        ),
      ],
    ),
  );
}
