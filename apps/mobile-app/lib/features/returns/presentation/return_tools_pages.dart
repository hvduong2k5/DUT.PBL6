import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/app_text_field.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_form_section.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/return_lookup_cubit.dart';

String _time(DateTime value) =>
    DateFormat('dd/MM/yyyy HH:mm').format(value.toLocal());

/// Order id field and lookup button shared by the three return tools.
class ReturnOrderLookup extends StatelessWidget {
  const ReturnOrderLookup({
    super.key,
    required this.controller,
    required this.button,
    required this.loading,
    required this.onChanged,
    required this.onLookup,
    this.enabled = true,
  });
  final TextEditingController controller;
  final String button;
  final bool loading, enabled;
  final VoidCallback onChanged, onLookup;

  @override
  Widget build(BuildContext context) => HeritageFormSection(
    title: 'Đơn hàng',
    children: [
      AppTextField(
        controller: controller,
        label: 'Mã đơn hàng',
        enabled: enabled,
        textInputAction: TextInputAction.search,
        onChanged: (_) => onChanged(),
        onSubmitted: (_) => onLookup(),
      ),
      const SizedBox(height: 8),
      const Text(
        'Mở từ chi tiết một đơn đã giao để mã đơn được điền sẵn.',
        style: TextStyle(fontSize: 13, color: AppColors.textMuted),
      ),
      const SizedBox(height: 16),
      AppPrimaryButton(
        label: button,
        loading: loading,
        onPressed: enabled ? onLookup : null,
      ),
    ],
  );
}

class ReturnLookupError extends StatelessWidget {
  const ReturnLookupError(this.message, {super.key});
  final String message;
  @override
  Widget build(BuildContext context) => Padding(
    key: const Key('return-lookup-error'),
    padding: const EdgeInsets.symmetric(vertical: 12),
    child: Semantics(
      liveRegion: true,
      child: Text(message, style: const TextStyle(color: AppColors.darkRed)),
    ),
  );
}

/// Ways to the return tools that are switched on.
class ReturnToolLinks extends StatelessWidget {
  const ReturnToolLinks({
    super.key,
    this.orderId,
    this.create = true,
    this.onOpen,
  });

  /// Fills in the order on the tool that opens.
  final String? orderId;

  /// An order page already has its own button to open a request.
  final bool create;
  final void Function(String location)? onOpen;

  @override
  Widget build(BuildContext context) {
    final features = AppFeatures.current;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final (feature, path, label) in [
          if (create)
            (
              AppFeature.returnCreate,
              AppRoutes.returnCreate,
              'Tạo yêu cầu trả hàng mới',
            ),
          (
            AppFeature.returnOptions,
            AppRoutes.returnPrepare,
            'Chuẩn bị yêu cầu trả hàng',
          ),
          (
            AppFeature.returnIntakeHistory,
            AppRoutes.returnIntakes,
            'Tra cứu yêu cầu đã gửi',
          ),
        ])
          if (features.enabled(feature))
            TextButton(
              onPressed: () {
                final location = Uri(
                  path: path,
                  queryParameters: orderId == null
                      ? null
                      : {'orderId': orderId},
                ).toString();
                onOpen == null ? context.push(location) : onOpen!(location);
              },
              child: Text(label, textAlign: TextAlign.center),
            ),
      ],
    );
  }
}

class _LookupPage<T> extends StatefulWidget {
  const _LookupPage({
    required this.title,
    required this.intro,
    required this.button,
    required this.orderId,
    required this.result,
  });
  final String title, intro, button, orderId;
  final List<Widget> Function(BuildContext context, T value) result;
  @override
  State<_LookupPage<T>> createState() => _LookupPageState<T>();
}

class _LookupPageState<T> extends State<_LookupPage<T>> {
  late final _order = TextEditingController(text: widget.orderId);

  @override
  void dispose() {
    _order.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppMobileHeader(title: widget.title, showBack: true),
    body: HeritageSurface(
      child: SafeArea(
        child: BlocBuilder<ReturnLookupCubit<T>, ReturnLookupState<T>>(
          builder: (context, state) {
            final cubit = context.read<ReturnLookupCubit<T>>();
            return ListView(
              padding: const EdgeInsets.all(20),
              children: [
                Text(widget.intro),
                ReturnOrderLookup(
                  controller: _order,
                  button: widget.button,
                  loading: state.loading,
                  onChanged: cubit.edited,
                  onLookup: () {
                    FocusScope.of(context).unfocus();
                    cubit.lookup(_order.text);
                  },
                ),
                if (state.loading) const AppLoadingView(),
                if (state.error case final error?) ReturnLookupError(error),
                if (state.value case final value?)
                  ...widget.result(context, value),
                if (state.canReload && !state.loading)
                  OutlinedButton(
                    onPressed: cubit.reload,
                    child: const Text('Tải lại trang này'),
                  ),
                TextButton(
                  onPressed: () => context.push(AppRoutes.returnCases),
                  child: const Text('Xem hồ sơ hậu mãi'),
                ),
                if (AppFeatures.current.enabled(AppFeature.support))
                  TextButton(
                    onPressed: () => context.push(AppRoutes.supportRequest),
                    child: const Text('Liên hệ hỗ trợ'),
                  ),
              ],
            );
          },
        ),
      ),
    ),
  );
}

/// What an order still allows to return. Nothing is reserved or sent.
class ReturnPreparePage extends StatelessWidget {
  const ReturnPreparePage({super.key, this.orderId = ''});
  final String orderId;

  @override
  Widget build(BuildContext context) => BlocProvider(
    create: (context) {
      final repository = context.read<ReturnsRepository>();
      return ReturnLookupCubit<ReturnOptions>(
        (order, _) => repository.options(order),
        validFor: (value) => value.validFor,
        fallback:
            'Chưa thể tải thông tin chuẩn bị trả hàng. Vui lòng thử lại sau.',
      );
    },
    child: _LookupPage<ReturnOptions>(
      title: 'Chuẩn bị trả hàng',
      intro:
          'Chỉ tra cứu đơn hàng của bạn. Màn hình này không tạo hồ sơ, không giữ chỗ và không hoàn tiền.',
      button: 'Tra cứu thông tin',
      orderId: orderId,
      result: (context, value) => [
        HeritageFormSection(
          title: 'Thông tin trả hàng',
          children: [
            Text(
              'Dữ liệu lúc ${_time(value.capturedAt)}. Hạn gửi yêu cầu: ${_time(value.eligibleUntil)}.',
            ),
            const SizedBox(height: 12),
            if (value.lines.isEmpty)
              const Text('Đơn này không còn sản phẩm có thể yêu cầu trả.')
            else
              for (final line in value.lines)
                Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Text(
                    '${line.name} · ${line.sku}\nĐã mua: ${line.purchased} · Còn có thể yêu cầu: ${line.available}',
                  ),
                ),
            const Text(
              'Số lượng chỉ để tham khảo, có thể chưa trừ yêu cầu đang xử lý. Đây không phải xác nhận chấp thuận hay báo giá hoàn tiền.',
              style: TextStyle(fontSize: 13, color: AppColors.textMuted),
            ),
            const SizedBox(height: 8),
            Text(
              'Mỗi yêu cầu có tối đa ${value.maxLines} dòng sản phẩm và ${value.maxFiles} ảnh. Mọi điều kiện được kiểm tra lại khi gửi.',
              style: const TextStyle(fontSize: 13, color: AppColors.textMuted),
            ),
            TextButton(
              onPressed: () => context.push('/orders/${value.orderId}'),
              child: const Text('Xem đơn hàng'),
            ),
          ],
        ),
      ],
    ),
  );
}

/// Requests Care has kept for an order. Reading them never sends one again.
class ReturnIntakesPage extends StatelessWidget {
  const ReturnIntakesPage({super.key, this.orderId = ''});
  final String orderId;

  @override
  Widget build(BuildContext context) => BlocProvider(
    create: (context) {
      final repository = context.read<ReturnsRepository>();
      return ReturnLookupCubit<ReturnIntakeHistory>(
        (order, after) => repository.intakes(order, after: after),
        validFor: (value) => value.validFor,
        fallback:
            'Chưa thể tra cứu yêu cầu. Kết quả chưa xác định, không gửi yêu cầu thay thế. Hãy tải lại sau hoặc liên hệ hỗ trợ.',
      );
    },
    child: _LookupPage<ReturnIntakeHistory>(
      title: 'Yêu cầu đã gửi',
      intro:
          'Chỉ xem các yêu cầu trả hàng đã lưu của bạn. Màn hình này không tạo, gửi lại hay hủy yêu cầu.',
      button: 'Tra cứu yêu cầu',
      orderId: orderId,
      result: (context, value) => [
        HeritageFormSection(
          title: 'Lịch sử yêu cầu',
          children: [
            Text('Cập nhật lúc ${_time(value.observedAt)}.'),
            const SizedBox(height: 8),
            const Text(
              'Lịch sử này chưa xác nhận việc trả hàng hay hoàn tiền. Không tự gửi lại yêu cầu nếu chưa rõ kết quả, hãy liên hệ hỗ trợ.',
              style: TextStyle(fontSize: 13, color: AppColors.textMuted),
            ),
            const SizedBox(height: 12),
            if (value.items.isEmpty)
              const Text(
                'Chưa có yêu cầu ở trang này. Hãy kiểm tra Hồ sơ hậu mãi trước khi gửi yêu cầu mới.',
              ),
            for (final item in value.items) ...[
              Text(
                item.state.label,
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              Text('Ghi nhận lúc ${_time(item.createdAt)}'),
              if (item.caseId case final id?)
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton(
                    onPressed: () => context.push(
                      '${AppRoutes.returnCases}/${Uri.encodeComponent(id)}',
                    ),
                    child: const Text('Mở hồ sơ đã tạo'),
                  ),
                ),
              const SizedBox(height: 12),
            ],
            if (value.nextAfter case final next?)
              OutlinedButton(
                onPressed: () => context
                    .read<ReturnLookupCubit<ReturnIntakeHistory>>()
                    .lookup(value.orderId, after: next),
                child: const Text('Xem trang sau'),
              ),
            TextButton(
              onPressed: () => context.push('/orders/${value.orderId}'),
              child: const Text('Xem đơn hàng'),
            ),
          ],
        ),
      ],
    ),
  );
}
