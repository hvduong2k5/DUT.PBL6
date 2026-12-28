import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/page_result.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

List<Article> articles(int count) => [
  for (var i = 1; i <= count; i++)
    Article(
      id: 'id-$i',
      title: 'Bài $i',
      slug: 'bai-$i',
      category: 'Văn hóa',
      summary: 'Tóm tắt $i',
      publishedAt: DateTime(2026, 12, 20),
      body: 'Nội dung $i',
    ),
];

/// Articles kept in memory; [error] makes every read fail.
class FakeArticles implements ArticlesRepository {
  FakeArticles(this.all);
  List<Article> all;
  Object? error;
  Future<PageResult<Article>> Function(int page)? onList;
  int calls = 0;
  final List<String> images = [];

  @override
  Future<PageResult<Article>> list({
    required int page,
    required int limit,
    String query = '',
  }) async {
    calls++;
    if (error case final error?) throw error;
    if (onList case final onList?) return onList(page);
    final found = all.where((a) => a.slug.contains(query)).toList();
    return PageResult(
      items: found.skip((page - 1) * limit).take(limit).toList(),
      total: found.length,
      page: page,
      pageSize: limit,
    );
  }

  @override
  Future<Article> bySlug(String slug) async {
    if (error case final error?) throw error;
    return all.firstWhere(
      (a) => a.slug == slug,
      orElse: () => throw const ApiException(
        Failure(kind: FailureKind.notFound, message: 'not found'),
      ),
    );
  }

  @override
  Future<String> imageUrl(String fileId) async {
    images.add(fileId);
    if (error case final error?) throw error;
    return 'assets/heritage/photos/story-tra-hue.jpg';
  }
}

/// The local app with only its articles replaced.
AppDependencies dependenciesWithArticles(ArticlesRepository articles) {
  final d = RepositoryFactory.create(mode: DataSourceMode.mock);
  return AppDependencies(
    mvpPurchaseRepository: d.mvpPurchaseRepository,
    mvpCheckoutRuntime: d.mvpCheckoutRuntime,
    mvpOrdersRuntime: d.mvpOrdersRuntime,
    catalogRepository: d.catalogRepository,
    cartRepository: d.cartRepository,
    checkoutRepository: d.checkoutRepository,
    ordersRepository: d.ordersRepository,
    addressRepository: d.addressRepository,
    authRepository: d.authRepository,
    notificationsRepository: d.notificationsRepository,
    promotionsRepository: d.promotionsRepository,
    customerAccountRepository: d.customerAccountRepository,
    guestOrdersRepository: d.guestOrdersRepository,
    supportRepository: d.supportRepository,
    capabilitiesRepository: d.capabilitiesRepository,
    traceRepository: d.traceRepository,
    returnsRepository: d.returnsRepository,
    b2bRepository: d.b2bRepository,
    reviewsRepository: d.reviewsRepository,
    recommendationsRepository: d.recommendationsRepository,
    aiChatRepository: d.aiChatRepository,
    articlesRepository: articles,
  );
}
