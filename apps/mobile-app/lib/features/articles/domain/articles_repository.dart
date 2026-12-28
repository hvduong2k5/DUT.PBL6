import 'package:equatable/equatable.dart';
import 'package:mobile_app/core/models/page_result.dart';

/// Slug format of `GET /api/v1/articles/{slug}` (customer-stable contract).
bool isArticleSlug(String value) =>
    value.length <= 200 &&
    RegExp(r'^[a-z0-9]+(?:-[a-z0-9]+)*$').hasMatch(value);

class ArticleImage extends Equatable {
  const ArticleImage({required this.fileId, this.alt = ''});
  final String fileId;
  final String alt;
  @override
  List<Object?> get props => [fileId, alt];
}

/// Published article. [body] is Markdown and is empty in list items.
class Article extends Equatable {
  const Article({
    required this.id,
    required this.title,
    required this.slug,
    this.category = '',
    this.summary = '',
    this.publishedAt,
    this.images = const [],
    this.body = '',
  });
  final String id;
  final String title;
  final String slug;
  final String category;
  final String summary;
  final DateTime? publishedAt;
  final List<ArticleImage> images;
  final String body;
  @override
  List<Object?> get props => [
    id,
    title,
    slug,
    category,
    summary,
    publishedAt,
    images,
    body,
  ];
}

abstract interface class ArticlesRepository {
  Future<PageResult<Article>> list({
    required int page,
    required int limit,
    String query = '',
  });

  Future<Article> bySlug(String slug);

  /// Address to show a photo now. It is short-lived, so it is asked for again
  /// on each display and never stored.
  Future<String> imageUrl(String fileId);
}
