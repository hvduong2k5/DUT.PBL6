import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/checkout/domain/checkout_models.dart';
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
    this.paymentMethod = PaymentMethod.vietqr,
    this.paymentFailure,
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
  final PaymentMethod paymentMethod;

  /// Why the store refuses [paymentMethod]; the other one may still work.
  final Failure? paymentFailure;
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
    final method = state.paymentMethod;
    final known = {for (final address in state.addresses) address.id};
    emit(
      MvpQuoteState(
        status: MvpQuoteStatus.loading,
        voucherCode: voucher,
        paymentMethod: method,
      ),
    );
    try {
      final cart = await _repository.cart();
      if (isClosed || revision != _revision) return;
      if (cart.items.isEmpty) {
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.emptyCart,
            cart: cart,
            voucherCode: voucher,
            paymentMethod: method,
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
          paymentMethod: method,
        ),
      );
    } catch (error) {
      if (!isClosed && revision == _revision) {
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.failure,
            message: _message(error),
            voucherCode: voucher,
            paymentMethod: method,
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
        paymentMethod: state.paymentMethod,
      ),
    );
  }

  /// Any quote was priced for the other method, so it no longer applies.
  void selectPayment(PaymentMethod method) {
    if (method == state.paymentMethod ||
        state.status == MvpQuoteStatus.quoting ||
        state.addressId == null) {
      return;
    }
    ++_revision;
    emit(
      MvpQuoteState(
        status: MvpQuoteStatus.editing,
        cart: state.cart,
        addresses: state.addresses,
        addressId: state.addressId,
        voucherCode: state.voucherCode,
        paymentMethod: method,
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
    final method = state.paymentMethod;
    // Order prices codes only for transfers; the code waits for one.
    final sent = method == PaymentMethod.vietqr ? voucher : null;
    emit(
      MvpQuoteState(
        status: MvpQuoteStatus.quoting,
        cart: cart,
        addresses: addresses,
        addressId: addressId,
        voucherCode: voucher,
        paymentMethod: method,
      ),
    );
    try {
      final quote = await _repository.quote(
        cartRevision: cart.revision,
        addressId: addressId,
        voucherCode: sent,
        paymentMethod: method,
      );
      if (isClosed || revision != _revision) return;
      if (quote.cartRevision != cart.revision ||
          quote.paymentMethod != method.apiValue ||
          quote.voucherCode != sent ||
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
          paymentMethod: method,
        ),
      );
    } catch (error) {
      if (isClosed || revision != _revision) return;
      final failure = error is ApiException ? error.failure : null;
      final voucherRefused =
          failure != null && sent != null && isVoucherFailure(failure);
      final methodRefused = const {
        'COD_NOT_AVAILABLE',
        'GUEST_CHECKOUT_DISABLED',
      }.contains(failure?.code);
      if (voucherRefused || methodRefused) {
        // Cart and address still hold; only this choice needs another look.
        emit(
          MvpQuoteState(
            status: MvpQuoteStatus.editing,
            cart: cart,
            addresses: addresses,
            addressId: addressId,
            voucherCode: voucher,
            paymentMethod: method,
            voucherFailure: voucherRefused ? failure : null,
            paymentFailure: methodRefused ? failure : null,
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
          paymentMethod: method,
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
      paymentMethod: state.paymentMethod,
    ),
  );

  String _message(Object error) => error is ApiException
      ? error.failure.message
      : 'Chưa thể lấy báo giá hợp lệ. Vui lòng tải lại giỏ và địa chỉ.';
}
