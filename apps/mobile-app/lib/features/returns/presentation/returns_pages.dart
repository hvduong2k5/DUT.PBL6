import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_form_section.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/config/app_config.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/app_text_field.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/returns_cubit.dart';
import 'package:uuid/uuid.dart';

class ReturnRequestPage extends StatefulWidget {
  const ReturnRequestPage({super.key, required this.orderId});
  final String orderId;
  @override
  State<ReturnRequestPage> createState() => _ReturnRequestPageState();
}

class _ReturnRequestPageState extends State<ReturnRequestPage> {
  final _details = TextEditingController(),
      _fileIds = TextEditingController(),
      _bank = TextEditingController(),
      _account = TextEditingController(),
      _holder = TextEditingController();
  String? _reason;
  final _quantities = <String, int>{};
  void _change(ReturnLine line, int delta) => setState(() {
    final value = (_quantities[line.id] ?? 0) + delta;
    value > 0 ? _quantities[line.id] = value : _quantities.remove(line.id);
  });

  @override
  void dispose() {
    for (final controller in [_details, _fileIds, _bank, _account, _holder]) {
      controller.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: const AppMobileHeader(title: 'Đổi trả & hậu mãi', showBack: true),
    body: HeritageSurface(
      child: SafeArea(
        child: BlocConsumer<ReturnsCubit, ReturnsState>(
          listener: (context, state) {
            if (state.createdId != null) {
              context.go(
                '/after-sales/${Uri.encodeComponent(state.createdId!)}',
              );
            }
          },
          builder: (context, state) {
            final cubit = context.read<ReturnsCubit>(), data = state.context;
            if (state.loading) return const AppLoadingView();
            if (data == null) {
              return AppErrorView(
                message: state.error ?? 'Chưa thể mở yêu cầu.',
                onRetry: () => cubit.load(widget.orderId),
              );
            }
            return ListView(
              padding: const EdgeInsets.all(20),
              children: [
                Text(
                  'Yêu cầu đổi trả & hoàn tiền',
                  style: Theme.of(context).textTheme.headlineMedium,
                ),
                const SizedBox(height: 12),
                SelectableText('Đơn #${data.orderId}'),
                const SizedBox(height: 12),
                const Text(
                  'Chọn các sản phẩm cần đổi trả trong đơn. Điều kiện và khoản hoàn được xác nhận sau khi gửi.',
                ),
                if (AppConfig.dataSourceMode == DataSourceMode.mock)
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: 12),
                    child: Text(
                      'Thử nghiệm local: không gửi hồ sơ hoặc chuyển tiền thật.',
                      style: TextStyle(color: AppColors.textMuted),
                    ),
                  ),
                if (data.unresolved case final unresolved?) ...[
                  _ReturnSection(
                    title: 'Yêu cầu chưa rõ kết quả',
                    children: [
                      Text(
                        state.error ??
                            (unresolved.canRetry
                                ? 'Lần gửi trước chưa có xác nhận từ hệ thống. Gửi lại đúng yêu cầu đó sẽ không tạo thêm hồ sơ.'
                                : 'Yêu cầu đã gửi cần được đối chiếu. Vui lòng liên hệ hỗ trợ, không tạo yêu cầu thay thế.'),
                      ),
                    ],
                  ),
                  if (unresolved.canRetry)
                    AppPrimaryButton(
                      label: 'Gửi lại đúng yêu cầu',
                      loading: state.pending,
                      onPressed: cubit.resume,
                    ),
                  TextButton(
                    onPressed: () => context.push(AppRoutes.returnCases),
                    child: const Text('Xem hồ sơ hậu mãi'),
                  ),
                  TextButton(
                    onPressed: () => context.push(AppRoutes.supportRequest),
                    child: const Text('Liên hệ hỗ trợ'),
                  ),
                ] else if (data.blockingMessage != null ||
                    data.lines.isEmpty) ...[
                  _ReturnSection(
                    title: 'Cần hỗ trợ kiểm tra đơn',
                    children: [
                      Text(
                        data.blockingMessage ??
                            'Chưa có sản phẩm khả dụng để gửi yêu cầu.',
                      ),
                    ],
                  ),
                  AppPrimaryButton(
                    label: 'Gửi yêu cầu hỗ trợ',
                    onPressed: () => context.push(AppRoutes.supportRequest),
                  ),
                  TextButton(
                    onPressed: () => context.push(AppRoutes.returnCases),
                    child: const Text('Xem hồ sơ hậu mãi'),
                  ),
                ] else ...[
                  _ReturnSection(
                    title: '1 · Chọn sản phẩm và số lượng',
                    children: [
                      for (final line in data.lines)
                        _ReturnLineRow(
                          line: line,
                          quantity: _quantities[line.id] ?? 0,
                          enabled: !state.pending,
                          onChanged: (delta) => _change(line, delta),
                        ),
                      if (data.lines.any((line) => line.price != null))
                        const Text(
                          'Giá trị tham chiếu không phải khoản hoàn đã duyệt.',
                          style: TextStyle(
                            fontSize: 13,
                            color: AppColors.textMuted,
                          ),
                        ),
                    ],
                  ),
                  _ReturnSection(
                    title: '2 · Lý do & tình trạng',
                    children: [
                      DropdownButtonFormField<String>(
                        initialValue: _reason,
                        isExpanded: true,
                        decoration: const InputDecoration(
                          labelText: 'Lý do yêu cầu',
                        ),
                        items: [
                          for (final entry in returnReasons.entries)
                            DropdownMenuItem(
                              value: entry.key,
                              child: Text(entry.value),
                            ),
                        ],
                        onChanged: state.pending
                            ? null
                            : (value) => setState(() => _reason = value),
                      ),
                      const SizedBox(height: 16),
                      AppTextField(
                        controller: _details,
                        label: 'Mô tả tình trạng',
                        maxLines: 5,
                        maxLength: 1000,
                        enabled: !state.pending,
                      ),
                    ],
                  ),
                  if (!data.collectsEvidenceAndBank)
                    const _ReturnSection(
                      title: '3 · Bằng chứng',
                      children: [
                        Text(
                          'Chưa cần ảnh để gửi yêu cầu. Nếu Ban Tri Kỷ cần xem ảnh, bạn có thể bổ sung trên website Gói Huế.',
                        ),
                      ],
                    )
                  else ...[
                    _ReturnSection(
                      title: '3 · Bằng chứng',
                      children: [
                        const Text(
                          'Nhập 1–5 mã tệp bằng chứng (file ID dạng UUID) của ảnh hoặc video đã được tải lên, mỗi dòng một mã.',
                        ),
                        const SizedBox(height: 12),
                        AppTextField(
                          controller: _fileIds,
                          label: 'Mã tệp bằng chứng',
                          maxLines: 4,
                          enabled: !state.pending,
                        ),
                        const Text('Ứng dụng hiện chưa có thao tác tải tệp.'),
                      ],
                    ),
                    _ReturnSection(
                      title: '4 · Tài khoản nhận hoàn tiền',
                      children: [
                        const Text(
                          'Nhập thông tin không có nghĩa yêu cầu đã được duyệt hoặc tiền đã được chuyển.',
                        ),
                        const SizedBox(height: 16),
                        AppTextField(
                          controller: _bank,
                          label: 'Mã ngân hàng',
                          maxLength: 30,
                          enabled: !state.pending,
                        ),
                        const SizedBox(height: 16),
                        AppTextField(
                          controller: _account,
                          label: 'Số tài khoản',
                          maxLength: 30,
                          keyboardType: TextInputType.number,
                          inputFormatters: [
                            FilteringTextInputFormatter.digitsOnly,
                          ],
                          enabled: !state.pending,
                        ),
                        const SizedBox(height: 16),
                        AppTextField(
                          controller: _holder,
                          label: 'Tên chủ tài khoản',
                          maxLength: 100,
                          enabled: !state.pending,
                        ),
                      ],
                    ),
                  ],
                  if (data.address.isNotEmpty)
                    _ReturnSection(
                      title: 'Thông tin giao hàng trong đơn',
                      children: [Text(data.address)],
                    ),
                  if (state.error != null)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 12),
                      child: Semantics(
                        liveRegion: true,
                        child: Text(
                          state.error!,
                          style: const TextStyle(color: AppColors.darkRed),
                        ),
                      ),
                    ),
                  AppPrimaryButton(
                    label: 'Gửi yêu cầu đổi trả',
                    loading: state.pending,
                    onPressed: () {
                      FocusScope.of(context).unfocus();
                      cubit.submit(
                        ReturnDraft(
                          orderId: data.orderId,
                          quantities: {
                            for (final line in data.lines)
                              if (_quantities.containsKey(line.id))
                                line.id: _quantities[line.id]!,
                          },
                          reason: _reason ?? '',
                          details: _details.text.trim(),
                          evidenceFileIds: _fileIds.text
                              .split(RegExp(r'\r?\n'))
                              .map((s) => s.trim())
                              .where((s) => s.isNotEmpty)
                              .toList(),
                          bank: _bank.text.trim().toUpperCase(),
                          account: _account.text.trim(),
                          holder: _holder.text.trim().toUpperCase(),
                        ),
                      );
                    },
                  ),
                ],
                TextButton(
                  onPressed: state.pending
                      ? null
                      : () => context.go(
                          '/orders/${Uri.encodeComponent(data.orderId)}',
                        ),
                  child: const Text('Về chi tiết đơn hàng'),
                ),
              ],
            );
          },
        ),
      ),
    ),
  );
}

class _ReturnLineRow extends StatelessWidget {
  const _ReturnLineRow({
    required this.line,
    required this.quantity,
    required this.enabled,
    required this.onChanged,
  });
  final ReturnLine line;
  final int quantity;
  final bool enabled;
  final ValueChanged<int> onChanged;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 12),
    child: Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                '${line.name} · ${line.variant}',
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              Text(
                [
                  'Có thể yêu cầu: ${line.maximum}',
                  if (line.price != null && quantity > 0)
                    'Tham chiếu: ${line.price!.times(quantity).format()}',
                ].join(' · '),
                style: const TextStyle(fontSize: 13),
              ),
            ],
          ),
        ),
        IconButton(
          tooltip: 'Giảm ${line.name}',
          onPressed: enabled && quantity > 0 ? () => onChanged(-1) : null,
          icon: const Icon(Icons.remove),
        ),
        Text('$quantity'),
        IconButton(
          tooltip: 'Tăng ${line.name}',
          onPressed: enabled && quantity < line.maximum
              ? () => onChanged(1)
              : null,
          icon: const Icon(Icons.add),
        ),
      ],
    ),
  );
}

class ReturnCasesPage extends StatelessWidget {
  const ReturnCasesPage({super.key});

  Future<void> _open(BuildContext context, String location) async {
    final cubit = context.read<ReturnCasesCubit>();
    await context.push(location);
    if (!cubit.isClosed) await cubit.load();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: const AppMobileHeader(title: 'Hồ sơ hậu mãi', showBack: true),
    body: HeritageSurface(
      child: SafeArea(
        child: BlocBuilder<ReturnCasesCubit, ReturnCasesState>(
          builder: (context, state) {
            final cubit = context.read<ReturnCasesCubit>();
            if (state.loading) return const AppLoadingView();
            if (state.items.isEmpty && state.error != null) {
              return AppErrorView(message: state.error!, onRetry: cubit.load);
            }
            final orders = TextButton(
              onPressed: () => _open(context, AppRoutes.orders),
              child: const Text('Chọn đơn đã giao để đổi trả'),
            );
            if (state.items.isEmpty) {
              return AppEmptyView(
                title: 'Chưa có hồ sơ hậu mãi',
                message:
                    'Để tạo yêu cầu, mở một đơn đã giao trong lịch sử đơn hàng.',
                icon: Icons.assignment_return_outlined,
                action: orders,
              );
            }
            return RefreshIndicator(
              onRefresh: cubit.load,
              child: ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(16),
                children: [
                  if (AppConfig.dataSourceMode == DataSourceMode.mock)
                    const Padding(
                      padding: EdgeInsets.only(bottom: 12),
                      child: Text(
                        'Thử nghiệm local: hồ sơ mẫu, không có giao dịch thật.',
                        style: TextStyle(color: AppColors.textMuted),
                      ),
                    ),
                  for (final item in state.items)
                    Card(
                      margin: const EdgeInsets.only(bottom: 12),
                      child: ListTile(
                        title: Text('#${item.number}'),
                        subtitle: Text(
                          [
                            item.statusLabel,
                            if (item.exchange.isNotEmpty) item.exchange,
                            if (item.refund?.applies ?? false)
                              item.refund!.label,
                            'Tạo lúc ${DateFormat('dd/MM/yyyy').format(item.createdAt.toLocal())}',
                          ].join('\n'),
                        ),
                        trailing: const Icon(Icons.chevron_right),
                        onTap: () => _open(
                          context,
                          '/after-sales/${Uri.encodeComponent(item.id)}',
                        ),
                      ),
                    ),
                  if (state.error != null)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 8),
                      child: Text(
                        state.error!,
                        style: const TextStyle(color: AppColors.darkRed),
                      ),
                    ),
                  if (state.hasMore)
                    OutlinedButton(
                      onPressed: state.loadingMore ? null : cubit.loadMore,
                      child: Text(
                        state.loadingMore ? 'Đang tải…' : 'Tải thêm hồ sơ',
                      ),
                    ),
                  orders,
                ],
              ),
            );
          },
        ),
      ),
    ),
  );
}

class ReturnCasePage extends StatefulWidget {
  const ReturnCasePage({super.key, required this.caseId});
  final String caseId;
  @override
  State<ReturnCasePage> createState() => _ReturnCasePageState();
}

class _ReturnCasePageState extends State<ReturnCasePage> {
  late Future<ReturnCase> _future;
  @override
  void initState() {
    super.initState();
    _load();
  }

  // Block body: setState rejects a callback that returns the future.
  void _load() {
    _future = context.read<ReturnsRepository>().detail(widget.caseId);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: const AppMobileHeader(title: 'Chi tiết hậu mãi', showBack: true),
    body: HeritageSurface(
      child: FutureBuilder<ReturnCase>(
        future: _future,
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const AppLoadingView();
          }
          if (!snapshot.hasData) {
            return AppErrorView(
              message: snapshot.error is ApiException
                  ? (snapshot.error as ApiException).failure.message
                  : 'Chưa thể tải hồ sơ hậu mãi.',
              onRetry: () => setState(_load),
            );
          }
          final data = snapshot.data!;
          return ListView(
            padding: const EdgeInsets.all(20),
            children: [
              Text(
                'Hồ sơ đổi trả',
                style: Theme.of(context).textTheme.headlineMedium,
              ),
              const SizedBox(height: 12),
              SelectableText('#${data.number}'),
              _ReturnSection(
                title: data.statusLabel,
                children: [
                  Text(
                    'Tạo lúc ${DateFormat('dd/MM/yyyy HH:mm').format(data.createdAt.toLocal())}',
                  ),
                ],
              ),
              if (data.lines.isNotEmpty)
                _ReturnSection(
                  title: 'Sản phẩm trong hồ sơ',
                  children: [
                    for (final line in data.lines)
                      Text('${line.name} × ${line.quantity}'),
                  ],
                ),
              if (data.reason.isNotEmpty)
                _ReturnSection(
                  title: 'Mô tả đã gửi',
                  children: [SelectableText(data.reason)],
                ),
              if (data.exchange.isNotEmpty)
                _ReturnSection(
                  title: 'Tiến độ đổi hàng',
                  children: [Text(data.exchange)],
                ),
              if (data.refund case final refund?)
                _ReturnSection(
                  title: 'Tiến độ hoàn tiền',
                  children: [
                    if (refund.applies && refund.amount.units > BigInt.zero)
                      Text(
                        refund.amount.format(),
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                    Text(refund.label),
                    if (refund.applies && !refund.confirmed)
                      const Text(
                        'Chưa có xác nhận hoàn tiền thành công. Phê duyệt yêu cầu không đồng nghĩa đã chuyển tiền.',
                      ),
                  ],
                ),
              if (data.supplements.isNotEmpty)
                _ReturnSection(
                  title: 'Lịch sử bổ sung',
                  children: [
                    for (final item in data.supplements)
                      Text(
                        '${DateFormat('dd/MM/yyyy HH:mm').format(item.time.toLocal())}\n${item.message}',
                      ),
                  ],
                ),
              if (data.needsInformation)
                _SupplementForm(value: data, onSent: () => setState(_load)),
              OutlinedButton(
                onPressed: () => setState(_load),
                child: const Text('Cập nhật trạng thái'),
              ),
              TextButton(
                onPressed: () => context.push(AppRoutes.supportRequest),
                child: const Text('Liên hệ hỗ trợ / bổ sung thông tin'),
              ),
              TextButton(
                onPressed: () =>
                    context.go('/orders/${Uri.encodeComponent(data.orderId)}'),
                child: const Text('Về đơn hàng'),
              ),
            ],
          );
        },
      ),
    ),
  );
}

class _SupplementForm extends StatefulWidget {
  const _SupplementForm({required this.value, required this.onSent});
  final ReturnCase value;
  final VoidCallback onSent;
  @override
  State<_SupplementForm> createState() => _SupplementFormState();
}

class _SupplementFormState extends State<_SupplementForm> {
  final _message = TextEditingController();
  String? _error, _sent, _key;
  bool _pending = false;
  @override
  void dispose() {
    _message.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    final text = _message.text.trim();
    if (text.isEmpty || utf8.encode(text).length > 2000) {
      setState(() => _error = 'Nhập nội dung bổ sung, tối đa 2.000 byte.');
      return;
    }
    if (_sent != text) {
      _sent = text;
      _key = const Uuid().v4();
    }
    setState(() {
      _pending = true;
      _error = null;
    });
    try {
      await context.read<ReturnsRepository>().supplement(
        widget.value,
        text,
        idempotencyKey: _key!,
      );
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _pending = false;
        _error = error is ApiException
            ? error.failure.message
            : 'Chưa gửi được nội dung bổ sung. Vui lòng thử lại.';
      });
      return;
    }
    if (mounted) widget.onSent();
  }

  @override
  Widget build(BuildContext context) => _ReturnSection(
    title: 'Bổ sung theo yêu cầu',
    children: [
      AppTextField(
        controller: _message,
        label: 'Nội dung bổ sung',
        errorText: _error,
        maxLines: 4,
        maxLength: 1000,
        enabled: !_pending,
      ),
      const SizedBox(height: 12),
      AppPrimaryButton(
        label: 'Gửi bổ sung',
        loading: _pending,
        onPressed: _send,
      ),
    ],
  );
}

class _ReturnSection extends StatelessWidget {
  const _ReturnSection({required this.title, required this.children});
  final String title;
  final List<Widget> children;
  @override
  Widget build(BuildContext context) =>
      HeritageFormSection(title: title, children: children);
}
