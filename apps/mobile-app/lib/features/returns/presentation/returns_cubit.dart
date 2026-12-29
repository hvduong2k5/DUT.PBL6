import 'dart:convert';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:uuid/uuid.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';

class ReturnsState {
  const ReturnsState({
    this.loading = false,
    this.pending = false,
    this.context,
    this.createdId,
    this.error,
  });
  final bool loading, pending;
  final ReturnFormContext? context;
  final String? createdId, error;
}

String _message(Object error, String fallback) =>
    error is ApiException ? error.failure.message : fallback;

class ReturnsCubit extends Cubit<ReturnsState> {
  ReturnsCubit(this._repository) : super(const ReturnsState());
  final ReturnsRepository _repository;
  String? _key, _fingerprint;

  Future<void> load(String orderId, {String? notice}) async {
    if (state.loading || state.pending) return;
    emit(const ReturnsState(loading: true));
    try {
      final ctx = await _repository.context(orderId);
      if (!isClosed) emit(ReturnsState(context: ctx, error: notice));
    } catch (e) {
      _fail(e);
    }
  }

  /// Forgets the order on screen. A request already sent stays stored.
  void reset() {
    if (state.loading || state.pending) return;
    emit(const ReturnsState());
  }

  void _fail(Object error) {
    if (isClosed) return;
    final ctx = state.context;
    emit(
      ReturnsState(
        context: error is ReturnUnresolvedException
            ? ctx?.locked(UnresolvedReturn(canRetry: error.canRetry))
            : ctx,
        error: _message(error, 'Chưa thể xử lý hồ sơ. Vui lòng thử lại.'),
      ),
    );
  }

  String? _invalid(ReturnFormContext ctx, ReturnDraft draft) {
    final maximum = {for (final line in ctx.lines) line.id: line.maximum};
    if (draft.orderId != ctx.orderId ||
        draft.quantities.isEmpty ||
        draft.quantities.entries.any(
          (e) => e.value < 1 || e.value > (maximum[e.key] ?? 0),
        ) ||
        !returnReasons.containsKey(draft.reason) ||
        draft.details.length < 10 ||
        draft.details.length > 1000) {
      return 'Chọn ít nhất một sản phẩm với số lượng hợp lệ, lý do và mô tả 10–1000 ký tự.';
    }
    if (draft.quantities.length > maxReturnLines) {
      return 'Mỗi yêu cầu có tối đa $maxReturnLines dòng sản phẩm.';
    }
    if (ctx.collectsEvidenceAndBank &&
        (draft.evidenceFileIds.isEmpty ||
            draft.evidenceFileIds.length > 5 ||
            !draft.evidenceFileIds.every(
              (value) => RegExp(
                r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
                caseSensitive: false,
              ).hasMatch(value),
            ) ||
            draft.bank.isEmpty ||
            !RegExp(r'^\d{6,30}$').hasMatch(draft.account) ||
            draft.holder.length < 2)) {
      return 'Kiểm tra 1–5 mã tệp bằng chứng (UUID) và thông tin ngân hàng hợp lệ.';
    }
    return null;
  }

  Future<void> submit(ReturnDraft draft) async {
    final ctx = state.context;
    if (ctx == null ||
        ctx.blockingMessage != null ||
        ctx.unresolved != null ||
        state.pending ||
        state.createdId != null) {
      return;
    }
    final invalid = _invalid(ctx, draft);
    if (invalid != null) {
      emit(ReturnsState(context: ctx, error: invalid));
      return;
    }
    if (ctx.expiresAt?.isBefore(DateTime.now()) ?? false) {
      await load(
        ctx.orderId,
        notice: 'Thông tin đơn vừa được cập nhật. Kiểm tra lại rồi gửi.',
      );
      return;
    }
    final fingerprint = jsonEncode([
      draft.orderId,
      draft.quantities,
      draft.reason,
      draft.details,
      draft.resolution.code,
      draft.evidenceFileIds,
      draft.bank,
      draft.account,
      draft.holder,
    ]);
    if (_fingerprint != fingerprint) {
      _fingerprint = fingerprint;
      _key = const Uuid().v4();
    }
    await _run(ctx, () => _repository.create(draft, idempotencyKey: _key!));
  }

  Future<void> resume() async {
    final ctx = state.context;
    if (ctx?.unresolved?.canRetry != true || state.pending) return;
    await _run(ctx!, () => _repository.resume(ctx.orderId));
  }

  Future<void> _run(
    ReturnFormContext ctx,
    Future<String> Function() send,
  ) async {
    emit(ReturnsState(context: ctx, pending: true));
    try {
      final id = await send();
      if (!isClosed) emit(ReturnsState(context: ctx, createdId: id));
    } catch (e) {
      _fail(e);
    }
  }

  @override
  Future<void> close() {
    _fingerprint = null;
    _key = null;
    return super.close();
  }
}

class ReturnCasesState {
  const ReturnCasesState({
    this.loading = false,
    this.loadingMore = false,
    this.items = const [],
    this.page = 0,
    this.hasMore = false,
    this.error,
  });
  final bool loading, loadingMore, hasMore;
  final List<ReturnCase> items;
  final int page;
  final String? error;
}

class ReturnCasesCubit extends Cubit<ReturnCasesState> {
  ReturnCasesCubit(this._repository) : super(const ReturnCasesState());
  final ReturnsRepository _repository;

  Future<void> load() async {
    if (state.loading || state.loadingMore) return;
    emit(const ReturnCasesState(loading: true));
    await _fetch(const [], 1);
  }

  Future<void> loadMore() async {
    final current = state;
    if (current.loading || current.loadingMore || !current.hasMore) return;
    emit(
      ReturnCasesState(
        items: current.items,
        page: current.page,
        hasMore: true,
        loadingMore: true,
      ),
    );
    await _fetch(current.items, current.page + 1);
  }

  Future<void> _fetch(List<ReturnCase> kept, int page) async {
    try {
      final result = await _repository.cases(page: page);
      if (isClosed) return;
      emit(
        ReturnCasesState(
          items: [...kept, ...result.items],
          page: page,
          hasMore: result.hasMore,
        ),
      );
    } catch (error) {
      if (isClosed) return;
      emit(
        ReturnCasesState(
          items: kept,
          page: page - 1,
          hasMore: page > 1,
          error: _message(
            error,
            'Chưa tải được hồ sơ hậu mãi. Vui lòng thử lại.',
          ),
        ),
      );
    }
  }
}
