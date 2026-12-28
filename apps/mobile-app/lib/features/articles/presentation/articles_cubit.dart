import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// Only messages written by the app are shown: the content service and the
/// gateway answer in English.
String _message(Object error) => switch (error) {
  ApiException(
    failure: Failure(
      kind: FailureKind.network || FailureKind.timeout,
      :final message,
    ),
  ) =>
    message,
  ApiException(failure: Failure(kind: FailureKind.rateLimited)) =>
    'Bạn thao tác quá nhanh. Vui lòng chờ rồi thử lại.',
  _ => 'Chưa thể tải bài viết. Vui lòng thử lại.',
};

enum ArticlesStatus { loading, ready, failure }

class ArticlesState extends Equatable {
  const ArticlesState({
    this.status = ArticlesStatus.loading,
    this.items = const [],
    this.query = '',
    this.page = 0,
    this.hasMore = false,
    this.loadingMore = false,
    this.moreFailed = false,
    this.message = '',
  });
  final ArticlesStatus status;
  final List<Article> items;
  final String query;
  final int page;
  final bool hasMore, loadingMore, moreFailed;
  final String message;

  ArticlesState more({bool loading = false, bool failed = false}) =>
      ArticlesState(
        status: status,
        items: items,
        query: query,
        page: page,
        hasMore: hasMore,
        loadingMore: loading,
        moreFailed: failed,
      );

  @override
  List<Object?> get props => [
    status,
    items,
    query,
    page,
    hasMore,
    loadingMore,
    moreFailed,
    message,
  ];
}

class ArticlesCubit extends Cubit<ArticlesState> {
  ArticlesCubit(this._repository, {this.pageSize = 20})
    : super(const ArticlesState());
  final ArticlesRepository _repository;
  final int pageSize;
  int _revision = 0;

  Future<void> load() => search(state.query);

  Future<void> search(String input) async {
    final revision = ++_revision, query = input.trim();
    emit(ArticlesState(query: query));
    try {
      final result = await _repository.list(
        page: 1,
        limit: pageSize,
        query: query,
      );
      if (isClosed || revision != _revision) return;
      emit(
        ArticlesState(
          status: ArticlesStatus.ready,
          items: result.items,
          query: query,
          page: 1,
          hasMore: result.hasMore,
        ),
      );
    } catch (error) {
      if (isClosed || revision != _revision) return;
      emit(
        ArticlesState(
          status: ArticlesStatus.failure,
          query: query,
          message: _message(error),
        ),
      );
    }
  }

  Future<void> loadMore() async {
    if (state.status != ArticlesStatus.ready ||
        state.loadingMore ||
        !state.hasMore) {
      return;
    }
    final revision = _revision, page = state.page + 1;
    emit(state.more(loading: true));
    try {
      final result = await _repository.list(
        page: page,
        limit: pageSize,
        query: state.query,
      );
      if (isClosed || revision != _revision) return;
      final shown = {for (final item in state.items) item.id};
      emit(
        ArticlesState(
          status: ArticlesStatus.ready,
          // A new article shifts the pages, so one can come back twice.
          items: [
            ...state.items,
            for (final item in result.items)
              if (!shown.contains(item.id)) item,
          ],
          query: state.query,
          page: page,
          hasMore: result.hasMore,
        ),
      );
    } catch (_) {
      if (isClosed || revision != _revision) return;
      emit(state.more(failed: true));
    }
  }
}

enum ArticleStatus { loading, ready, notFound, failure }

class ArticleState extends Equatable {
  const ArticleState({
    this.status = ArticleStatus.loading,
    this.article,
    this.message = '',
  });
  final ArticleStatus status;
  final Article? article;
  final String message;
  @override
  List<Object?> get props => [status, article, message];
}

class ArticleCubit extends Cubit<ArticleState> {
  ArticleCubit(this._repository) : super(const ArticleState());
  final ArticlesRepository _repository;
  int _revision = 0;

  Future<void> load(String slug) async {
    final revision = ++_revision;
    emit(const ArticleState());
    ArticleState next;
    try {
      next = ArticleState(
        status: ArticleStatus.ready,
        article: await _repository.bySlug(slug),
      );
    } on ApiException catch (error) {
      next = error.failure.kind == FailureKind.notFound
          ? const ArticleState(status: ArticleStatus.notFound)
          : ArticleState(
              status: ArticleStatus.failure,
              message: _message(error),
            );
    } catch (error) {
      next = ArticleState(
        status: ArticleStatus.failure,
        message: _message(error),
      );
    }
    if (!isClosed && revision == _revision) emit(next);
  }
}
