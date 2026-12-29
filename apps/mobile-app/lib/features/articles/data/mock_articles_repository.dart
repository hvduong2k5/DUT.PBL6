import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/models/page_result.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// Sample articles for local UI work; photos are bundled assets.
class MockArticlesRepository implements ArticlesRepository {
  const MockArticlesRepository();

  @override
  Future<PageResult<Article>> list({
    required int page,
    required int limit,
    String query = '',
  }) async {
    final text = query.toLowerCase();
    final found = _samples
        .where((a) => '${a.title}\n${a.body}'.toLowerCase().contains(text))
        .toList();
    return PageResult(
      items: found.skip((page - 1) * limit).take(limit).toList(),
      total: found.length,
      page: page,
      pageSize: limit,
    );
  }

  @override
  Future<Article> bySlug(String slug) async => _samples.firstWhere(
    (a) => a.slug == slug,
    orElse: () => throw const ApiException(
      Failure(
        kind: FailureKind.notFound,
        message: 'Bài viết không tồn tại hoặc chưa được xuất bản.',
      ),
    ),
  );

  @override
  Future<String> imageUrl(String fileId) async =>
      'assets/heritage/photos/$fileId.jpg';
}

final _samples = [
  Article(
    id: 'sample-1',
    title: 'Bên chén trà Huế',
    slug: 'ben-chen-tra-hue',
    category: 'Văn hóa',
    summary: 'Thong thả một chén trà bên đĩa mè xửng.',
    publishedAt: DateTime(2026, 12, 20),
    images: const [
      ArticleImage(fileId: 'story-tra-hue', alt: 'Rót trà Huế bên đĩa mè xửng'),
    ],
    body:
        '## Lời mời ngồi lại\n'
        'Một miếng **mè xửng** dẻo thơm mùi mạch nha, nhấp cùng ngụm '
        '*trà sen* ấm nóng.\n\n'
        'Đọc tiếp: [Dưới mái nhà rường](/bai-viet/duoi-mai-nha-ruong)',
  ),
  Article(
    id: 'sample-2',
    title: 'Dưới mái nhà rường',
    slug: 'duoi-mai-nha-ruong',
    category: 'Di sản',
    summary: 'Hiên nhà rường và cảm hứng cho những hộp quà.',
    publishedAt: DateTime(2026, 12, 12),
    images: const [
      ArticleImage(fileId: 'story-nha-ruong', alt: 'Hiên nhà rường xứ Huế'),
    ],
    body:
        'Hộp quà lấy cảm hứng từ nhịp mái hiên nhà rường và cổng thành '
        'cổ kính.',
  ),
  Article(
    id: 'sample-3',
    title: 'Chọn quà biếu từ Huế',
    slug: 'chon-qua-bieu-tu-hue',
    category: 'Quà tặng',
    summary: 'Gợi ý chọn hộp quà cho người thân.',
    publishedAt: DateTime(2026, 12, 5),
    images: const [
      ArticleImage(fileId: 'sp-hop-qua-doan-vien', alt: 'Hộp quà Đoàn Viên'),
    ],
    body: '### Cho gia đình\nMột hộp quà nhiều vị để cả nhà cùng thưởng thức.',
  ),
  Article(
    id: 'sample-4',
    title: 'Mè xửng và những vị quen',
    slug: 'me-xung-va-nhung-vi-quen',
    category: 'Ẩm thực',
    summary: 'Vị mè rang và mạch nha trong thức quà xứ Huế.',
    publishedAt: DateTime(2026, 11, 28),
    body: 'Mè xửng ngon nhất khi dùng cùng một ấm trà nóng.',
  ),
];
