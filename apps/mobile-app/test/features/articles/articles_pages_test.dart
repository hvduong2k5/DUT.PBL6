import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/models/page_result.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/presentation/latest_articles.dart';

import '../../support/fake_articles.dart';

const _error = 'Chưa thể tải bài viết. Vui lòng thử lại.';
final _all = find.text('Xem tất cả bài viết');

Future<void> _open(
  WidgetTester tester,
  ArticlesRepository repository,
  String location, {
  double textScale = 1,
}) async {
  tester.view.physicalSize = const Size(393, 852);
  tester.view.devicePixelRatio = 1;
  tester.platformDispatcher.textScaleFactorTestValue = textScale;
  addTearDown(tester.view.reset);
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  await tester.pumpWidget(
    OmaApp(
      initialLocation: location,
      dependencies: dependenciesWithArticles(repository),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _scrollTo(WidgetTester tester, Finder target) async {
  await tester.scrollUntilVisible(
    target,
    300,
    scrollable: find
        .descendant(
          of: find.byKey(const Key('home-content-scroll')),
          matching: find.byType(Scrollable),
        )
        .first,
  );
  await tester.pumpAndSettle();
}

void main() {
  tearDown(() => AppFeatures.current = const AppFeatures.all());

  group('list', () {
    testWidgets('shows a loader, then the articles', (tester) async {
      final reply = Completer<PageResult<Article>>();
      final repository = FakeArticles(articles(1))
        ..onList = (_) => reply.future;
      await tester.pumpWidget(
        OmaApp(
          initialLocation: '/articles',
          dependencies: dependenciesWithArticles(repository),
        ),
      );
      await tester.pump(const Duration(seconds: 1));
      expect(find.byType(AppLoadingView), findsOneWidget);
      reply.complete(
        PageResult(items: articles(1), total: 1, page: 1, pageSize: 20),
      );
      await tester.pumpAndSettle();
      expect(find.text('Bài 1'), findsOneWidget);
      expect(find.text('Tóm tắt 1'), findsOneWidget);
      expect(find.text('VĂN HÓA · 20/12/2026'), findsOneWidget);
    });

    testWidgets('says when there is no article', (tester) async {
      await _open(tester, FakeArticles([]), '/articles');
      expect(find.text('Chưa có bài viết'), findsOneWidget);
    });

    testWidgets('recovers from an error with a reload', (tester) async {
      final repository = FakeArticles(articles(1))..error = StateError('off');
      await _open(tester, repository, '/articles');
      expect(find.text(_error), findsOneWidget);
      repository.error = null;
      await tester.tap(find.text('Thử lại'));
      await tester.pumpAndSettle();
      expect(find.text('Bài 1'), findsOneWidget);
      expect(find.text(_error), findsNothing);
    });

    testWidgets('pulling down reads the list again', (tester) async {
      final repository = FakeArticles(articles(1));
      await _open(tester, repository, '/articles');
      repository.all = articles(2);
      await tester.fling(find.text('Bài 1'), const Offset(0, 400), 1000);
      await tester.pumpAndSettle();
      expect(find.text('Bài 2'), findsOneWidget);
    });

    testWidgets('search narrows the list and can find nothing', (tester) async {
      await _open(tester, FakeArticles(articles(2)), '/articles');
      await tester.enterText(find.byType(TextField), 'bai-2');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
      expect(find.text('Bài 1'), findsNothing);
      expect(find.text('Bài 2'), findsOneWidget);
      await tester.enterText(find.byType(TextField), 'zzz');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
      expect(find.text('Chưa có bài viết phù hợp'), findsOneWidget);
    });

    testWidgets('loads the next page on request', (tester) async {
      await _open(tester, FakeArticles(articles(21)), '/articles');
      final list = find.descendant(
        of: find.byKey(const Key('articles-list')),
        matching: find.byType(Scrollable),
      );
      await tester.scrollUntilVisible(
        find.text('Xem thêm bài viết'),
        600,
        scrollable: list.first,
      );
      await tester.tap(find.text('Xem thêm bài viết'));
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        find.text('Bài 21'),
        300,
        scrollable: list.first,
      );
      expect(find.text('Xem thêm bài viết'), findsNothing);
    });
  });

  group('detail', () {
    testWidgets('opens from the list and goes back to it', (tester) async {
      await _open(tester, FakeArticles(articles(1)), '/articles');
      await tester.tap(find.text('Bài 1'));
      await tester.pumpAndSettle();
      expect(find.text('Nội dung 1', findRichText: true), findsOneWidget);
      await tester.tap(find.byTooltip('Quay lại'));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('articles-list')), findsOneWidget);
    });

    testWidgets('a missing article leads back to the list', (tester) async {
      await _open(tester, FakeArticles(articles(1)), '/articles/khong-co');
      expect(find.text('Không tìm thấy bài viết'), findsOneWidget);
      expect(find.text('Thử lại'), findsNothing);
      await tester.tap(_all);
      await tester.pumpAndSettle();
      expect(find.text('Bài 1'), findsOneWidget);
    });

    testWidgets('recovers from an error with a reload', (tester) async {
      final repository = FakeArticles(articles(1))..error = StateError('off');
      await _open(tester, repository, '/articles/bai-1');
      expect(find.text(_error), findsOneWidget);
      repository.error = null;
      await tester.tap(find.text('Thử lại'));
      await tester.pumpAndSettle();
      expect(find.text('Nội dung 1', findRichText: true), findsOneWidget);
    });

    testWidgets('a photo that fails can be asked for again', (tester) async {
      final repository = _BrokenPhoto([
        const Article(
          id: 'a',
          title: 'Có ảnh',
          slug: 'co-anh',
          images: [ArticleImage(fileId: 'file-1', alt: 'Ấm trà')],
          body: 'Nội dung',
        ),
      ]);
      await _open(tester, repository, '/articles/co-anh');
      expect(find.text('Có ảnh'), findsWidgets);
      expect(find.text('Tải lại ảnh'), findsOneWidget);
      repository.broken = false;
      await tester.tap(find.text('Tải lại ảnh'));
      await tester.pumpAndSettle();
      expect(repository.images, ['file-1', 'file-1']);
      expect(find.text('Tải lại ảnh'), findsNothing);
      expect(find.bySemanticsLabel('Ấm trà'), findsWidgets);
    });

    testWidgets('a link to another article opens it in the app', (
      tester,
    ) async {
      await _open(
        tester,
        FakeArticles([
          ...articles(1),
          const Article(
            id: 'x',
            title: 'Có liên kết',
            slug: 'co-lien-ket',
            body: '[Đọc bài 1](/bai-viet/bai-1)',
          ),
        ]),
        '/articles/co-lien-ket',
      );
      await tester.tapOnText(find.textRange.ofSubstring('Đọc bài 1'));
      await tester.pumpAndSettle();
      expect(find.text('Nội dung 1', findRichText: true), findsOneWidget);
    });
  });

  group('home', () {
    testWidgets('shows at most three articles and opens them all', (
      tester,
    ) async {
      await _open(tester, FakeArticles(articles(5)), '/');
      await _scrollTo(tester, _all);
      for (final title in ['Bài 1', 'Bài 2', 'Bài 3']) {
        expect(find.text(title, skipOffstage: false), findsOneWidget);
      }
      expect(find.text('Bài 4', skipOffstage: false), findsNothing);
      await tester.tap(_all);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('articles-list')), findsOneWidget);
    });

    testWidgets('says when there is no article yet', (tester) async {
      await _open(tester, FakeArticles([]), '/');
      await _scrollTo(tester, _all);
      expect(
        find.text('Chưa có bài viết', skipOffstage: false),
        findsOneWidget,
      );
    });

    testWidgets('recovers from an error without the rest of Home', (
      tester,
    ) async {
      final repository = FakeArticles(articles(1))..error = StateError('off');
      await _open(tester, repository, '/');
      await _scrollTo(tester, find.text(_error));
      repository.error = null;
      final retry = find.text('Thử lại');
      await tester.ensureVisible(retry);
      await tester.pumpAndSettle();
      await tester.tap(retry);
      await tester.pumpAndSettle();
      expect(find.text('Bài 1', skipOffstage: false), findsOneWidget);
    });

    testWidgets('scrolling away and back does not read again', (tester) async {
      final repository = FakeArticles(articles(1));
      await _open(tester, repository, '/');
      await _scrollTo(tester, _all);
      final home = find.byKey(const Key('home-content-scroll'));
      await tester.fling(home, const Offset(0, 6000), 8000);
      await tester.pumpAndSettle();
      await _scrollTo(tester, _all);
      expect(repository.calls, 1);
    });
  });

  testWidgets('large text fits on a small phone', (tester) async {
    for (final path in ['/articles', '/articles/bai-1']) {
      await _open(tester, FakeArticles(articles(3)), path, textScale: 2);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    }
    // The Home block alone: the other Home sections have their own limits.
    await tester.pumpWidget(
      RepositoryProvider<ArticlesRepository>.value(
        value: FakeArticles(articles(3)),
        child: MaterialApp(
          home: Scaffold(body: ListView(children: const [LatestArticles()])),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Bài 1'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a build without articles hides every entry', (tester) async {
    AppFeatures.current = const AppFeatures.only({});
    final repository = FakeArticles(articles(1));
    await _open(tester, repository, '/articles');
    expect(find.byKey(const Key('feature-unavailable')), findsOneWidget);
    await tester.tap(find.text('Về trang chủ'));
    await tester.pumpAndSettle();
    await tester.drag(
      find.byKey(const Key('home-content-scroll')),
      const Offset(0, -9000),
    );
    await tester.pumpAndSettle();
    expect(_all, findsNothing);
    expect(repository.calls, 0);
  });
}

class _BrokenPhoto extends FakeArticles {
  _BrokenPhoto(super.all);
  bool broken = true;
  @override
  Future<String> imageUrl(String fileId) async {
    final url = await super.imageUrl(fileId);
    if (broken) throw StateError('expired');
    return url;
  }
}
