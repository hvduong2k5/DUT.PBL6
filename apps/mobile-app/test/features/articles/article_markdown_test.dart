import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/features/articles/domain/article_markdown.dart';

const _fileId = '21f3dfd5-62f8-43fb-8fcb-a29969836a36';

void main() {
  test('headings and paragraphs become separate blocks', () {
    final blocks = parseArticleBody(
      '# Một\n## Hai\n### Ba\nĐoạn\ntiếp\n\nCuối',
    );
    expect(blocks.map((b) => b.heading), [1, 2, 3, 0, 0]);
    expect(blocks.map((b) => b.spans.map((s) => s.text).join()), [
      'Một',
      'Hai',
      'Ba',
      'Đoạn\ntiếp',
      'Cuối',
    ]);
  });

  test('inline styles and links are recognised', () {
    final spans = parseArticleBody(
      'Trà **sen** và *mè* `code` [xem](https://example.com/a)',
    ).single.spans;
    expect(spans.where((s) => s.bold).single.text, 'sen');
    expect(spans.where((s) => s.italic).single.text, 'mè');
    expect(spans.where((s) => s.code).single.text, 'code');
    final link = spans.where((s) => s.link != null).single;
    expect((link.text, link.link), ('xem', 'https://example.com/a'));
  });

  test('HTML and unsafe links stay plain text', () {
    final html = parseArticleBody('<script>alert(1)</script>').single;
    expect(html.spans.single.text, '<script>alert(1)</script>');
    final spans = parseArticleBody('[mở](javascript:alert)').single.spans;
    expect(spans.map((s) => s.text).join(), 'mở');
    expect(spans.every((s) => s.link == null), isTrue);
  });

  test('a link to another article opens inside the app', () {
    final span = parseArticleBody('[bài khác](/bai-viet/tra-hue)');
    expect(span.single.spans.single.link, '/articles/tra-hue');
  });

  test('an image is its own block between the text around it', () {
    final blocks = parseArticleBody(
      'Trước ![Ấm trà](https://cdn.example.com/a.jpg) sau',
    );
    expect(blocks, hasLength(3));
    expect(blocks[1].image, 'https://cdn.example.com/a.jpg');
    expect(blocks[1].alt, 'Ấm trà');
  });

  test('a storefront media path is read by its file id', () {
    final block = parseArticleBody(
      '![Trà](/api/content/media/$_fileId)',
    ).single;
    expect(block.imageFileId, _fileId);
    expect(block.image, isNull);
  });

  test('an image without a safe address leaves its description', () {
    final block = parseArticleBody('![Ấm trà](file:///a.jpg)').single;
    expect(block.image, isNull);
    expect(block.spans.single.text, 'Ấm trà');
  });

  test('an empty body has no blocks', () {
    expect(parseArticleBody('  \n\n '), isEmpty);
  });
}
