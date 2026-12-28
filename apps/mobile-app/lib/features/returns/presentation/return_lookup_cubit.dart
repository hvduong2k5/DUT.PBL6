import 'dart:async';

import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/network/api_exception.dart';

class ReturnLookupState<T> {
  const ReturnLookupState({
    this.loading = false,
    this.canReload = false,
    this.value,
    this.error,
  });
  final bool loading;

  /// Whether a lookup was made that the customer can ask for again.
  final bool canReload;
  final T? value;
  final String? error;
}

/// One read about an order, made only when the customer asks for it.
///
/// The answer describes a moment, so it is removed once it is too old. It is
/// never refreshed or retried here.
class ReturnLookupCubit<T> extends Cubit<ReturnLookupState<T>> {
  ReturnLookupCubit(
    this._read, {
    required this.validFor,
    required this.fallback,
  }) : super(ReturnLookupState<T>());
  final Future<T> Function(String orderId, String? after) _read;
  final Duration Function(T value) validFor;
  final String fallback;
  (String, String?)? _query;
  Timer? _expiry;
  int _epoch = 0;

  Future<void> lookup(String orderId, {String? after}) async {
    if (state.loading) return;
    final order = orderId.trim();
    _clear();
    if (order.isEmpty) {
      emit(ReturnLookupState<T>(error: 'Nhập mã đơn hàng.'));
      return;
    }
    _query = (order, after);
    final epoch = _epoch;
    emit(ReturnLookupState<T>(loading: true, canReload: true));
    try {
      final value = await _read(order, after);
      if (isClosed || epoch != _epoch) return;
      emit(ReturnLookupState<T>(canReload: true, value: value));
      _expiry = Timer(validFor(value), _expire);
    } catch (error) {
      if (isClosed || epoch != _epoch) return;
      emit(
        ReturnLookupState<T>(
          canReload: true,
          error: error is ApiException ? error.failure.message : fallback,
        ),
      );
    }
  }

  /// Repeats the lookup on screen, for the same page.
  Future<void> reload() async {
    if (_query case (final order, final after)) {
      await lookup(order, after: after);
    }
  }

  /// The order id changed: what is shown, or on its way, is about another one.
  void edited() {
    _clear();
    emit(ReturnLookupState<T>());
  }

  void _clear() {
    _epoch++;
    _expiry?.cancel();
    _query = null;
  }

  void _expire() => emit(
    ReturnLookupState<T>(
      canReload: true,
      error: 'Thông tin tra cứu đã cũ. Hãy tra cứu lại trước khi tiếp tục.',
    ),
  );

  @override
  Future<void> close() {
    _expiry?.cancel();
    return super.close();
  }
}
