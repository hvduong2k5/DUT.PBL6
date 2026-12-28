import 'package:mobile_app/features/articles/domain/articles_repository.dart';

/// A run of text with one style. [link] is an https address or an app route.
class ArticleSpan {
  const ArticleSpan(
    this.text, {
    this.bold = false,
    this.italic = false,
    this.code = false,
    this.link,
  });
  final String text;
  final bool bold, italic, code;
  final String? link;
}

/// A heading (1-3), a paragraph (heading 0) or an image.
class ArticleBlock {
  const ArticleBlock.text(this.spans, {this.heading = 0})
    : image = null,
      imageFileId = null,
      alt = '';
  const ArticleBlock.image({this.image, this.imageFileId, this.alt = ''})
    : spans = const [],
      heading = 0;
  final List<ArticleSpan> spans;
  final int heading;
  final String? image;
  final String? imageFileId;
  final String alt;
}

final _heading = RegExp(r'^(#{1,3}) (.+)$');
final _image = RegExp(r'!\[([^\]]*)\]\(([^)]+)\)');
final _inline = RegExp(
  r'\[([^\]]+)\]\(([^)]+)\)|\*\*(.+?)\*\*|\*(.+?)\*|`(.+?)`',
);
final _storefrontMedia = RegExp(r'^/api/content/media/([0-9a-fA-F-]{36})$');

/// Reads the Markdown subset the storefront renders (`markdown.ts`): headings,
/// bold, italic, code, links and images. Anything else, HTML included, stays
/// plain text.
List<ArticleBlock> parseArticleBody(String body) {
  final blocks = <ArticleBlock>[];
  final paragraph = <String>[];
  void flush() {
    blocks.addAll(_paragraph(paragraph.join('\n')));
    paragraph.clear();
  }

  for (final line in body.replaceAll('\r\n', '\n').split('\n')) {
    final heading = _heading.firstMatch(line);
    if (heading != null) {
      flush();
      blocks.add(
        ArticleBlock.text(
          _spans(heading[2]!.trim()),
          heading: heading[1]!.length,
        ),
      );
    } else if (line.trim().isEmpty) {
      flush();
    } else {
      paragraph.add(line);
    }
  }
  flush();
  return blocks;
}

List<ArticleBlock> _paragraph(String source) {
  final blocks = <ArticleBlock>[];
  // An image that cannot be shown leaves its description in the sentence.
  final text = source.replaceAllMapped(
    _image,
    (m) => _imageBlock(m) == null ? m[1]! : m[0]!,
  );
  void addText(String part) {
    if (part.trim().isNotEmpty) {
      blocks.add(ArticleBlock.text(_spans(part.trim())));
    }
  }

  var end = 0;
  for (final match in _image.allMatches(text)) {
    addText(text.substring(end, match.start));
    blocks.add(_imageBlock(match)!);
    end = match.end;
  }
  addText(text.substring(end));
  return blocks;
}

ArticleBlock? _imageBlock(Match match) {
  final source = match[2]!.trim(), alt = match[1]!.trim();
  final fileId = _storefrontMedia.firstMatch(source)?[1];
  if (fileId != null) {
    return ArticleBlock.image(imageFileId: fileId, alt: alt);
  }
  return _isHttps(source) ? ArticleBlock.image(image: source, alt: alt) : null;
}

List<ArticleSpan> _spans(
  String text, {
  bool bold = false,
  bool italic = false,
  String? link,
}) {
  final spans = <ArticleSpan>[];
  void plain(String part) {
    if (part.isNotEmpty) {
      spans.add(ArticleSpan(part, bold: bold, italic: italic, link: link));
    }
  }

  var end = 0;
  for (final match in _inline.allMatches(text)) {
    plain(text.substring(end, match.start));
    end = match.end;
    if (match[5] case final code?) {
      spans.add(ArticleSpan(code, code: true, link: link));
    } else {
      spans.addAll(
        _spans(
          match[1] ?? match[3] ?? match[4]!,
          bold: bold || match[3] != null,
          italic: italic || match[4] != null,
          link: match[2] == null ? link : _link(match[2]!.trim()),
        ),
      );
    }
  }
  plain(text.substring(end));
  return spans;
}

/// Storefront article links open in the app; other relative links do not.
String? _link(String target) {
  const list = '/bai-viet', detail = '/bai-viet/';
  if (target == list) return '/articles';
  if (target.startsWith(detail)) {
    final slug = target.substring(detail.length);
    return isArticleSlug(slug) ? '/articles/$slug' : null;
  }
  return _isHttps(target) ? target : null;
}

bool _isHttps(String value) {
  final uri = Uri.tryParse(value);
  return uri != null && uri.scheme == 'https' && uri.host.isNotEmpty;
}
