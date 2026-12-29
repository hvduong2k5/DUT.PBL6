import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/page_result.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// Public Kong routes `content-public-articles` and `media-public-view-url`.
/// Always read as a visitor, so an expired session cannot hide an article.
class RestArticlesRepository implements ArticlesRepository {
  const RestArticlesRepository(this._client);
  final ApiClient _client;
  static final _fileId = RegExp(
    r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$',
  );
  static const _notFound = ApiException(
    Failure(
      kind: FailureKind.notFound,
      message: 'Bài viết không tồn tại hoặc chưa được xuất bản.',
    ),
  );

  @override
  Future<PageResult<Article>> list({
    required int page,
    required int limit,
    String query = '',
  }) async {
    final json = await _client.getJson(
      '/api/v1/articles',
      query: {'page': page, 'limit': limit, if (query.isNotEmpty) 'q': query},
      anonymous: true,
    );
    if (json case {
      'items': final List items,
      'total': final int total,
      'page': final int page,
      'limit': final int limit,
    }) {
      return PageResult(
        items: [for (final item in items) _article(item)],
        total: total,
        page: page,
        pageSize: limit,
      );
    }
    throw const FormatException('Unexpected article list');
  }

  @override
  Future<Article> bySlug(String slug) async {
    if (!isArticleSlug(slug)) throw _notFound;
    return _article(
      await _client.getJson('/api/v1/articles/$slug', anonymous: true),
    );
  }

  @override
  Future<String> imageUrl(String fileId) async {
    if (!_fileId.hasMatch(fileId)) throw _notFound;
    final json = await _client.getJson(
      '/api/v1/media/$fileId/view-url',
      anonymous: true,
    );
    final url = json['url'];
    if (url is! String || !RegExp(r'^https?://').hasMatch(url)) {
      throw const FormatException('Unexpected photo address');
    }
    return url;
  }

  static Article _article(Object? json) {
    if (json case {
      'id': final String id,
      'title': final String title,
      'slug': final String slug,
    } when title.isNotEmpty && isArticleSlug(slug)) {
      final seo = json['seo'], media = json['media'];
      return Article(
        id: id,
        title: title,
        slug: slug,
        category: json['category'] as String? ?? '',
        summary: seo is Map ? seo['description'] as String? ?? '' : '',
        publishedAt: DateTime.tryParse(json['published_at'] as String? ?? ''),
        body: json['body'] as String? ?? '',
        images: [
          if (media is List)
            for (final item in media)
              if (item case {
                'kind': 'image',
                'file_id': final String fileId,
              } when fileId.isNotEmpty)
                ArticleImage(fileId: fileId, alt: item['alt'] as String? ?? ''),
        ],
      );
    }
    throw const FormatException('Unexpected article');
  }
}
