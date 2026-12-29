import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_models.dart';
import 'package:mobile_app/features/checkout/domain/mvp_purchase_repository.dart';
import 'package:mobile_app/features/checkout/domain/voucher_code.dart';

enum MvpQuoteStatus {
  initial,
  loading,
  emptyCart,
  noAddress,
  editing,
  quoting,
  ready,
  failure,
}

class MvpQuoteState {
  const MvpQuoteState({
    this.status = MvpQuoteStatus.initial,
    this.cart,
    this.addresses = const [],
    this.addressId,
    this.quote,
    this.message,
    this.voucherCode,
    this.voucherFailure,
  });
  final MvpQuoteStatus status;
  final MvpCart? cart;
  final List<MvpSavedAddress> addresses;
  final String? addressId, message;
  final MvpQuote? quote;

  /// Sent with every quote until removed, even after a refusal: dropping it
  /// quietly would quote the full price.
  final String? voucherCode;
  final Failure? voucherFailure;
  bool usableAt(DateTime now) =>
      status == MvpQuoteStatus.ready && (quote?.isUsableAt(now) ?? false);
}

class MvpQuoteCubit extends Cubit<MvpQuoteState> {
  MvpQuoteCubit(this._repository, {DateTime Function()? now})
    : _now = now ?? DateTime.now,
      super(const MvpQuoteState());
  final MvpPurchaseRepository _repository;
  final DateTime Function() _now;
  int _revision = 0;

  /// With [chooseNew], an address added since the last load becomes the choice.
  Future<void> load({bool chooseNew = false}) async {
    final revision = ++_revision;
    final selected = state.addressId, voucher = state.voucherCode;
    final known = {for (final address in state.addresses) address.id};
    emit(MvpQuoteState(status: MvpQuoteStatus.loading, voucherCode: voucher));
    try {
      final cart = await _repository.cart();
      if (isClosed || revision != _revision) return;
      if (cart.items.isEmpty) {
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.emptyCart,
            cart: cart,
            voucherCode: voucher,
          ),
        );
        return;
      }
      final addresses = List<MvpSavedAddress>.unmodifiable(
        (await _repository.savedAddresses()).where((address) => address.usable),
      );
      if (isClosed || revision != _revision) return;
      final address =
          addresses
              .where((a) => chooseNew && !known.contains(a.id))
              .firstOrNull ??
          addresses.where((a) => a.id == selected).firstOrNull ??
          addresses.where((a) => a.isDefault).firstOrNull ??
          addresses.firstOrNull;
      emit(
        MvpQuoteState(
          status: address == null
              ? MvpQuoteStatus.noAddress
              : MvpQuoteStatus.editing,
          cart: cart,
          addresses: addresses,
          addressId: address?.id,
          voucherCode: voucher,
        ),
      );
    } catch (error) {
      if (!isClosed && revision == _revision) {
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.failure,
            message: _message(error),
            voucherCode: voucher,
          ),
        );
      }
    }
  }

  void selectAddress(String id) {
    if (!state.addresses.any((a) => a.id == id)) return;
    ++_revision;
    emit(
      MvpQuoteState(
        status: MvpQuoteStatus.editing,
        cart: state.cart,
        addresses: state.addresses,
        addressId: id,
        voucherCode: state.voucherCode,
      ),
    );
  }

  Future<void> refreshQuote() async {
    // Re-read cart and saved addresses before asking for a replacement quote.
    final revision = _revision + 1;
    await load();
    if (!isClosed &&
        revision == _revision &&
        state.status == MvpQuoteStatus.editing) {
      await requestQuote();
    }
  }

  Future<void> requestQuote() async {
    if (state.status == MvpQuoteStatus.quoting ||
        state.cart == null ||
        state.cart!.items.isEmpty ||
        state.addressId == null) {
      return;
    }
    final revision = ++_revision,
        cart = state.cart!,
        addressId = state.addressId!;
    final addresses = state.addresses, voucher = state.voucherCode;
    emit(
      MvpQuoteState(
        status: MvpQuoteStatus.quoting,
        cart: cart,
        addresses: addresses,
        addressId: addressId,
        voucherCode: voucher,
      ),
    );
    try {
      final quote = await _repository.quote(
        cartRevision: cart.revision,
        addressId: addressId,
        voucherCode: voucher,
      );
      if (isClosed || revision != _revision) return;
      if (quote.cartRevision != cart.revision ||
          quote.paymentMethod != 'VIETQR' ||
          quote.voucherCode != voucher ||
          quote.sourceAddressId != null && quote.sourceAddressId != addressId ||
          !quote.isUsableAt(_now())) {
        throw const FormatException('Expired or mismatched quote');
      }
      emit(
        MvpQuoteState(
          status: MvpQuoteStatus.ready,
          cart: cart,
          addresses: addresses,
          addressId: addressId,
          quote: quote,
          voucherCode: voucher,
        ),
      );
    } catch (error) {
      if (isClosed || revision != _revision) return;
      if (error is ApiException &&
          voucher != null &&
          isVoucherFailure(error.failure)) {
        // Cart and address still hold; only the code needs another look.
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.editing,
            cart: cart,
            addresses: addresses,
            addressId: addressId,
            voucherCode: voucher,
            voucherFailure: error.failure,
          ),
        );
        return;
      }
      // Discard stale authority. Retry starts with load(), not a new order.
      emit(
        MvpQuoteState(
          status: MvpQuoteStatus.failure,
          message: _message(error),
          voucherCode: voucher,
        ),
      );
    }
  }

  /// Quotes the cart with [raw]; the server decides what it is worth.
  Future<void> applyVoucher(String raw) async {
    if (state.status == MvpQuoteStatus.quoting) return;
    final code = normalizeVoucher(raw);
    if (code == null || !isVoucherCode(code)) {
      _setVoucher(
        state.voucherCode,
        failure: Failure(
          kind: FailureKind.validation,
          message: code == null
              ? 'Vui lòng nhập mã ưu đãi.'
              : malformedVoucherMessage,
        ),
      );
      return;
    }
    _setVoucher(code);
    await requestQuote();
  }

  Future<void> removeVoucher() async {
    if (state.status == MvpQuoteStatus.quoting) return;
    final requote = state.voucherCode != null;
    _setVoucher(null);
    if (requote) await requestQuote();
  }

  void _setVoucher(String? code, {Failure? failure}) => emit(
    MvpQuoteState(
      status: state.status,
      cart: state.cart,
      addresses: state.addresses,
      addressId: state.addressId,
      quote: state.quote,
      message: state.message,
      voucherCode: code,
      voucherFailure: failure,
    ),
  );

  String _message(Object error) => error is ApiException
      ? error.failure.message
      : 'Chưa thể lấy báo giá hợp lệ. Vui lòng tải lại giỏ và địa chỉ.';
}
