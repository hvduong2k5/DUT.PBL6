import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/page_result.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/presentation/articles_cubit.dart';

import '../../support/fake_articles.dart';

void main() {
  test('loads the next page after the current one', () async {
    final repository = FakeArticles(articles(5));
    final cubit = ArticlesCubit(repository, pageSize: 2);
    await cubit.load();
    expect(cubit.state.status, ArticlesStatus.ready);
    expect(cubit.state.items, hasLength(2));
    await cubit.loadMore();
    await cubit.loadMore();
    expect(cubit.state.items.map((a) => a.slug), [
      for (final a in articles(5)) a.slug,
    ]);
    expect(cubit.state.hasMore, isFalse);
    await cubit.loadMore();
    expect(repository.calls, 3);
    await cubit.close();
  });

  test('an article repeated across pages is shown once', () async {
    final all = articles(3);
    final repository = FakeArticles(all)
      ..onList = (page) async => PageResult(
        items: page == 1 ? [all[0], all[1]] : [all[1], all[2]],
        total: 3,
        page: page,
        pageSize: 2,
      );
    final cubit = ArticlesCubit(repository, pageSize: 2);
    await cubit.load();
    await cubit.loadMore();
    expect(cubit.state.items, all);
    await cubit.close();
  });

  test('a failed next page keeps what is shown and can be retried', () async {
    final repository = FakeArticles(articles(3));
    final cubit = ArticlesCubit(repository, pageSize: 2);
    await cubit.load();
    repository.error = StateError('offline');
    await cubit.loadMore();
    expect(cubit.state.status, ArticlesStatus.ready);
    expect(cubit.state.items, hasLength(2));
    expect(cubit.state.moreFailed, isTrue);
    repository.error = null;
    await cubit.loadMore();
    expect(cubit.state.items, hasLength(3));
    expect(cubit.state.moreFailed, isFalse);
    await cubit.close();
  });

  test('a failure is explained in Vietnamese and a reload recovers', () async {
    final repository = FakeArticles(articles(1))
      ..error = const ApiException(
        Failure(kind: FailureKind.server, message: 'internal error'),
      );
    final cubit = ArticlesCubit(repository);
    await cubit.load();
    expect(cubit.state.status, ArticlesStatus.failure);
    expect(cubit.state.message, 'Chưa thể tải bài viết. Vui lòng thử lại.');
    repository.error = null;
    await cubit.load();
    expect(cubit.state.status, ArticlesStatus.ready);
    expect(cubit.state.items, hasLength(1));
    await cubit.close();
  });

  test('a slow old search never replaces the newer one', () async {
    final slow = Completer<PageResult<Article>>();
    final repository = FakeArticles(articles(2))..onList = (_) => slow.future;
    final cubit = ArticlesCubit(repository);
    final old = cubit.search('cũ');
    repository.onList = null;
    await cubit.search('bai-1');
    slow.complete(
      PageResult(items: articles(2), total: 2, page: 1, pageSize: 20),
    );
    await old;
    expect(cubit.state.query, 'bai-1');
    expect(cubit.state.items.single.slug, 'bai-1');
    await cubit.close();
  });

  test('a detail tells a missing article from a failed load', () async {
    final repository = FakeArticles(articles(1));
    final cubit = ArticleCubit(repository);
    await cubit.load('khong-co');
    expect(cubit.state.status, ArticleStatus.notFound);
    repository.error = StateError('offline');
    await cubit.load('bai-1');
    expect(cubit.state.status, ArticleStatus.failure);
    repository.error = null;
    await cubit.load('bai-1');
    expect(cubit.state.status, ArticleStatus.ready);
    expect(cubit.state.article?.slug, 'bai-1');
    await cubit.close();
  });
}
