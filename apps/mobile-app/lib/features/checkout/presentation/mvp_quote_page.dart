import 'dart:async';
import 'package:flutter/material.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_frame.dart';
import 'package:mobile_app/core/widgets/app_secondary_button.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:google_fonts/google_fonts.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_primary_button.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/auth/presentation/auth_return_location.dart';
import 'package:mobile_app/features/checkout/presentation/payment_method_options.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/voucher_code.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_quote_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/mvp_checkout_cubit.dart';
import 'package:mobile_app/features/checkout/presentation/quote_voucher_section.dart';
import 'package:mobile_app/app/router/routes.dart';

class MvpQuotePage extends StatefulWidget {
  const MvpQuotePage({
    super.key,
    this.localPreview = false,
    this.now,
    this.checkoutEnabled = false,
    this.guest = false,
  });
  final bool localPreview;

  /// A visitor has one typed address instead of an address book.
  final bool guest;
  final bool checkoutEnabled;
  final DateTime Function()? now;
  @override
  State<MvpQuotePage> createState() => _MvpQuotePageState();
}

class _MvpQuotePageState extends State<MvpQuotePage> {
  Timer? _timer;
  final _voucher = TextEditingController();
  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && context.read<MvpQuoteCubit>().state.quote != null) {
        setState(() {});
      }
    });
  }

  Future<void> _addAddress([MvpSavedAddress? typed]) async {
    final cubit = context.read<MvpQuoteCubit>();
    final requote = cubit.state.quote != null;
    final saved = await context.push<bool>(
      AppRoutes.addressForm,
      extra: typed == null
          ? null
          : Address(
              id: typed.id,
              recipientName: typed.recipient,
              phoneNumber: typed.phone,
              streetAddress: typed.street,
              ward: typed.wardName ?? '',
              province: typed.provinceName ?? '',
              wardCode: typed.wardCode,
              provinceCode: typed.provinceCode,
            ),
    );
    if (saved != true || cubit.isClosed) return;
    await cubit.load(chooseNew: true);
    if (requote && !cubit.isClosed) await cubit.requestQuote();
  }

  void _selectPayment(PaymentMethod method) {
    final cubit = context.read<MvpQuoteCubit>(), before = cubit.state;
    if (method == before.paymentMethod) return;
    cubit.selectPayment(method);
    if (before.quote != null || before.paymentFailure != null) {
      cubit.requestQuote();
    }
  }

  void _applyVoucher() {
    _voucher.text = normalizeVoucher(_voucher.text) ?? '';
    context.read<MvpQuoteCubit>().applyVoucher(_voucher.text);
  }

  void _removeVoucher() {
    _voucher.clear();
    context.read<MvpQuoteCubit>().removeVoucher();
  }

  /// Quotes with whatever the code field holds now.
  void _quote() {
    final cubit = context.read<MvpQuoteCubit>();
    final typed = normalizeVoucher(_voucher.text);
    if (cubit.state.paymentMethod == PaymentMethod.vietqr &&
        typed != cubit.state.voucherCode) {
      typed == null ? _removeVoucher() : _applyVoucher();
    } else {
      cubit.state.quote == null ? cubit.requestQuote() : cubit.refreshQuote();
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    _voucher.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: const AppMobileHeader(title: 'Báo giá cả giỏ', showBack: true),
    body: HeritageSurface(
      child: SafeArea(
        child: BlocBuilder<MvpQuoteCubit, MvpQuoteState>(
          builder: (context, state) {
            final cubit = context.read<MvpQuoteCubit>();
            final checkout = widget.checkoutEnabled
                ? context.watch<MvpCheckoutCubit>().state
                : null;
            if (state.status == MvpQuoteStatus.initial ||
                state.status == MvpQuoteStatus.loading) {
              return const AppLoadingView();
            }
            if (state.status == MvpQuoteStatus.failure) {
              return AppErrorView(
                message: state.message ?? 'Chưa thể tải báo giá.',
                onRetry: cubit.load,
              );
            }
            if (state.status == MvpQuoteStatus.emptyCart) {
              return AppEmptyView(
                title: 'Giỏ hàng trống',
                message: 'Thêm sản phẩm để xem báo giá.',
                action: TextButton(
                  onPressed: () => context.go('/catalog'),
                  child: const Text('Khám phá sản phẩm'),
                ),
              );
            }
            if (state.status == MvpQuoteStatus.noAddress) {
              return AppEmptyView(
                title: 'Chưa có địa chỉ giao hàng',
                message: widget.guest
                    ? 'Nhập địa chỉ nhận hàng để xem phí giao và tổng tiền. Bạn không cần đăng nhập.'
                    : 'Thêm địa chỉ nhận hàng để xem phí giao và tổng tiền. Giỏ hàng của bạn vẫn được giữ lại.',
                icon: Icons.location_on_outlined,
                action: Column(
                  children: [
                    AppPrimaryButton(
                      label: widget.guest
                          ? 'Nhập địa chỉ nhận hàng'
                          : 'Thêm địa chỉ',
                      icon: Icons.add,
                      onPressed: _addAddress,
                    ),
                    if (!widget.guest)
                      TextButton(
                        onPressed: cubit.load,
                        child: const Text('Tải lại địa chỉ'),
                      ),
                  ],
                ),
              );
            }
            final quote = state.quote;
            final usable = state.usableAt((widget.now ?? DateTime.now)());
            final pending = state.status == MvpQuoteStatus.quoting;
            final items = quote?.items ?? state.cart!.items;
            final selected = state.addresses
                .where((a) => a.id == state.addressId)
                .first;
            final provinceCode =
                quote?.address.provinceCode ?? selected.provinceCode;
            final wardCode = quote?.address.wardCode ?? selected.wardCode;
            // Names describe a snapshot only when its canonical codes still match.
            final province = provinceCode == selected.provinceCode
                ? selected.provinceName ?? provinceCode
                : provinceCode;
            final ward =
                wardCode == selected.wardCode &&
                    provinceCode == selected.provinceCode
                ? selected.wardName ?? wardCode
                : wardCode;
            return ListView(
              padding: const EdgeInsets.all(16),
              children: [
                if (widget.localPreview)
                  const Padding(
                    padding: EdgeInsets.only(bottom: 12),
                    child: Text(
                      'Dữ liệu thử nghiệm trên thiết bị. Không tạo đơn hoặc thanh toán thật.',
                    ),
                  ),
                if (checkout?.unresolved == true ||
                    checkout?.storageBlocked == true)
                  OutlinedButton(
                    onPressed: () => context.push(AppRoutes.checkoutOperation),
                    child: const Text('Tiếp tục yêu cầu trước đó'),
                  ),
                if (checkout?.message != null) Text(checkout!.message!),
                Text(
                  'Kiểm tra đơn trước khi mua',
                  style: Theme.of(context).textTheme.headlineMedium,
                ),
                const SizedBox(height: 8),
                const Text(
                  'Báo giá áp dụng cho toàn bộ giỏ. Giá và phí giao hàng được kiểm tra trước khi xác nhận.',
                ),
                const SizedBox(height: 20),
                Text(
                  'Địa chỉ nhận hàng',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
                const SizedBox(height: 12),
                if (!widget.guest) ...[
                  DropdownButtonFormField<String>(
                    key: ValueKey(state.addressId),
                    initialValue: state.addressId,
                    isExpanded: true,
                    decoration: const InputDecoration(
                      labelText: 'Địa chỉ đã lưu',
                    ),
                    items: state.addresses
                        .map(
                          (a) => DropdownMenuItem(
                            value: a.id,
                            child: Text(
                              a.recipient,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        )
                        .toList(),
                    onChanged: pending
                        ? null
                        : (id) {
                            if (id == null) return;
                            cubit.selectAddress(id);
                            if (quote != null) cubit.requestQuote();
                          },
                  ),
                  const SizedBox(height: 12),
                ],
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(quote?.address.recipient ?? selected.recipient),
                        Text(quote?.address.phone ?? selected.phone),
                        Text(quote?.address.street ?? selected.street),
                        Text('$ward, $province'),
                      ],
                    ),
                  ),
                ),
                // Sample quotes always use their own fixed address.
                if (!widget.localPreview)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: TextButton.icon(
                      onPressed: pending
                          ? null
                          : () => _addAddress(widget.guest ? selected : null),
                      icon: Icon(
                        widget.guest ? Icons.edit_outlined : Icons.add,
                      ),
                      label: Text(
                        widget.guest ? 'Sửa địa chỉ' : 'Thêm địa chỉ khác',
                      ),
                    ),
                  ),
                const SizedBox(height: 16),
                Text(
                  'Toàn bộ sản phẩm (${items.length} dòng)',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
                for (final item in items)
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(item.name ?? item.sku),
                          Text('Số lượng: ${item.quantity}'),
                          Text(
                            item.unitPrice == null
                                ? 'Giá sẽ được xác nhận trong báo giá'
                                : 'Đơn giá: ${item.unitPrice!.format()}',
                          ),
                        ],
                      ),
                    ),
                  ),
                const SizedBox(height: 16),
                Text(
                  'Phương thức thanh toán',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
                const SizedBox(height: 12),
                PaymentMethodOptions(
                  selected: state.paymentMethod,
                  onChanged: pending ? null : _selectPayment,
                ),
                if (state.paymentFailure case final failure?) ...[
                  const SizedBox(height: 8),
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      failure.message,
                      style: const TextStyle(color: AppColors.darkRed),
                    ),
                  ),
                  if (widget.guest && failure.code == 'GUEST_CHECKOUT_DISABLED')
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton(
                        onPressed: () => context.push(
                          authLocation(AppRoutes.login, AppRoutes.quoteReview),
                        ),
                        child: const Text('Đăng nhập'),
                      ),
                    ),
                ],
                const SizedBox(height: 16),
                QuoteVoucherSection(
                  state: state,
                  controller: _voucher,
                  guest: widget.guest,
                  onApply: _applyVoucher,
                  onRemove: _removeVoucher,
                ),
                if (quote != null) ...[
                  const SizedBox(height: 16),
                  HeritageFrame(
                    level: HeritageFrameLevel.functional,
                    padding: const EdgeInsets.fromLTRB(16, 12, 28, 12),
                    child: Column(
                      children: [
                        _Amount('Tiền hàng', quote.subtotal.format()),
                        _Amount('Phí giao hàng', quote.shippingFee.format()),
                        for (final (label, amount) in quote.discountRows)
                          _Amount(label, amount),
                        const Divider(height: 16),
                        _Amount(
                          'Tổng báo giá',
                          quote.total.format(),
                          emphasis: true,
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      usable
                          ? 'Có hiệu lực đến ${DateFormat('HH:mm:ss dd/MM/yyyy').format(quote.validUntil.toLocal())}'
                          : 'Báo giá đã hết hạn. Vui lòng lấy báo giá mới và kiểm tra lại.',
                    ),
                  ),
                  const SizedBox(height: 12),
                  if (!widget.checkoutEnabled)
                    const Text(
                      'Chưa thể đặt hàng trong phiên này. Báo giá chưa tạo đơn và chưa giữ hàng.',
                    ),
                  if (widget.checkoutEnabled) ...[
                    Text(
                      state.paymentMethod == PaymentMethod.cod
                          ? 'Xác nhận để gửi yêu cầu tạo đơn. Bạn trả ${quote.total.format()} khi nhận hàng.'
                          : 'Xác nhận để gửi yêu cầu tạo đơn. Chỉ thanh toán sau khi đơn được tạo thành công.',
                    ),
                    const SizedBox(height: 12),
                    AppPrimaryButton(
                      label: checkout?.attempt?.input.quoteId == quote.id
                          ? 'Xem kết quả yêu cầu'
                          : 'Xác nhận đặt hàng',
                      loading: checkout?.busy ?? false,
                      onPressed: checkout?.attempt?.input.quoteId == quote.id
                          ? () => context.push(AppRoutes.checkoutOperation)
                          : usable && checkout?.canStart == true
                          ? () async {
                              // A code typed but not applied yet would be lost.
                              if (state.paymentMethod == PaymentMethod.vietqr &&
                                  normalizeVoucher(_voucher.text) !=
                                      state.voucherCode) {
                                return _quote();
                              }
                              final controller = context
                                  .read<MvpCheckoutCubit>();
                              await controller.start(quote);
                              if (context.mounted &&
                                  controller.state.attempt?.input.quoteId ==
                                      quote.id) {
                                context.push(AppRoutes.checkoutOperation);
                              }
                            }
                          : null,
                    ),
                  ],
                ],
                const SizedBox(height: 20),
                // One primary action per screen: while a usable quote can be
                // confirmed, requoting is secondary; otherwise it is primary.
                if (quote == null || !usable || !widget.checkoutEnabled)
                  AppPrimaryButton(
                    label: quote == null
                        ? 'Lấy báo giá cả giỏ'
                        : 'Lấy báo giá mới',
                    loading: pending,
                    onPressed: _quote,
                  )
                else
                  AppSecondaryButton(
                    label: pending ? 'Đang xử lý...' : 'Lấy báo giá mới',
                    onPressed: pending ? null : _quote,
                  ),
                const SizedBox(height: 8),
                OutlinedButton(
                  onPressed: pending ? null : () => context.go('/cart'),
                  child: const Text('Về giỏ hàng'),
                ),
              ],
            );
          },
        ),
      ),
    ),
  );
}

class _Amount extends StatelessWidget {
  const _Amount(this.label, this.value, {this.emphasis = false});
  final String label, value;
  final bool emphasis;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 6),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.baseline,
      textBaseline: TextBaseline.alphabetic,
      children: [
        Expanded(
          child: Text(
            label,
            style: emphasis
                ? const TextStyle(fontWeight: FontWeight.w700)
                : null,
          ),
        ),
        const SizedBox(width: 12),
        Text(
          value,
          textAlign: TextAlign.end,
          style: emphasis
              ? GoogleFonts.playfairDisplay(
                  fontSize: 20,
                  fontWeight: FontWeight.w700,
                  color: AppColors.brickRed,
                  fontFeatures: const [FontFeature.liningFigures()],
                )
              : Theme.of(context).textTheme.titleMedium,
        ),
      ],
    ),
  );
}
