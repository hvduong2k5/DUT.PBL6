import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/articles/data/mock_articles_repository.dart';
import 'package:mobile_app/features/articles/data/rest_articles_repository.dart';

import '../../support/fake_api.dart';

const _fileId = '21f3dfd5-62f8-43fb-8fcb-a29969836a36';

Map<String, Object?> _json({String slug = 'tra-hue', String? body}) => {
  'id': '0d2a1c55-4c1b-4a53-9f7e-0f2f0f2f0f2f',
  'title': 'Bên chén trà Huế',
  'slug': slug,
  'body': ?body,
  'category': 'Văn hóa',
  'seo': {
    'title': 'Trà Huế',
    'description': 'Câu chuyện trà',
    'keywords': <String>[],
    'canonical_url': '',
  },
  'media': [
    {'file_id': _fileId, 'alt': 'Ấm trà', 'kind': 'image'},
    {'file_id': 'video-id', 'alt': '', 'kind': 'video'},
  ],
  'published_at': '2026-12-20T08:00:00Z',
  'created_at': '2026-12-19T08:00:00Z',
};

Matcher _failsWith(FailureKind kind) =>
    throwsA(isA<ApiException>().having((e) => e.failure.kind, 'kind', kind));

void main() {
  test('the list is read as a visitor and keeps paging metadata', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'items': [_json()],
        'total': 21,
        'page': 2,
        'limit': 10,
      }),
    );
    final page = await RestArticlesRepository(
      api.client,
    ).list(page: 2, limit: 10, query: 'trà');

    final request = api.requests.single;
    expect(request.path, '/api/v1/articles');
    expect(request.queryParameters, {'page': 2, 'limit': 10, 'q': 'trà'});
    expect(request.extra['anonymous'], isTrue);
    expect(page.hasMore, isTrue);
    final article = page.items.single;
    expect(article.title, 'Bên chén trà Huế');
    expect(article.summary, 'Câu chuyện trà');
    expect(article.publishedAt, DateTime.utc(2026, 12, 20, 8));
  });

  test('a blank query is not sent', () async {
    final api = FakeApi(
      (_) => const FakeReply({
        'items': <Object>[],
        'total': 0,
        'page': 1,
        'limit': 20,
      }),
    );
    final page = await RestArticlesRepository(
      api.client,
    ).list(page: 1, limit: 20);
    expect(api.requests.single.queryParameters.containsKey('q'), isFalse);
    expect(page.items, isEmpty);
    expect(page.hasMore, isFalse);
  });

  test('the detail has the body and only its images', () async {
    final api = FakeApi((_) => FakeReply(_json(body: '## Trà sen')));
    final article = await RestArticlesRepository(api.client).bySlug('tra-hue');
    expect(api.requests.single.path, '/api/v1/articles/tra-hue');
    expect(api.requests.single.extra['anonymous'], isTrue);
    expect(article.body, '## Trà sen');
    expect(article.images.single.fileId, _fileId);
    expect(article.images.single.alt, 'Ấm trà');
  });

  test('a slug outside the contract is not found without a request', () async {
    final api = FakeApi((_) => FakeReply(_json()));
    final repository = RestArticlesRepository(api.client);
    for (final slug in ['', 'Tra-Hue', '../admin', 'tra--hue', 'a' * 201]) {
      await expectLater(
        repository.bySlug(slug),
        _failsWith(FailureKind.notFound),
      );
    }
    expect(api.requests, isEmpty);
  });

  test('a malformed reply is an error, not an empty article', () async {
    final repository = RestArticlesRepository(
      FakeApi((_) => const FakeReply({'unexpected': true})).client,
    );
    await expectLater(repository.bySlug('tra-hue'), throwsFormatException);
    await expectLater(
      repository.list(page: 1, limit: 3),
      throwsFormatException,
    );
  });

  test('a photo address is issued for its file each time', () async {
    var issued = 0;
    final api = FakeApi(
      (_) => FakeReply({'url': 'https://media.example.com/${++issued}'}),
    );
    final repository = RestArticlesRepository(api.client);
    expect(await repository.imageUrl(_fileId), 'https://media.example.com/1');
    expect(await repository.imageUrl(_fileId), 'https://media.example.com/2');
    expect(api.requests.first.path, '/api/v1/media/$_fileId/view-url');
    expect(api.requests.first.extra['anonymous'], isTrue);
  });

  test('an invalid file or photo address is refused', () async {
    final api = FakeApi((_) => const FakeReply({'url': 'file:///etc/passwd'}));
    final repository = RestArticlesRepository(api.client);
    await expectLater(
      repository.imageUrl('../admin'),
      _failsWith(FailureKind.notFound),
    );
    expect(api.requests, isEmpty);
    await expectLater(repository.imageUrl(_fileId), throwsFormatException);
  });

  test('sample articles page, search and open by slug', () async {
    const repository = MockArticlesRepository();
    final latest = await repository.list(page: 1, limit: 3);
    expect(latest.items, hasLength(3));
    expect(latest.hasMore, isTrue);
    expect((await repository.list(page: 2, limit: 3)).items, isNotEmpty);
    expect(
      (await repository.list(page: 1, limit: 20, query: 'không có')).items,
      isEmpty,
    );
    final article = await repository.bySlug(latest.items.first.slug);
    expect(article.body, isNotEmpty);
    await expectLater(
      repository.bySlug('khong-co'),
      _failsWith(FailureKind.notFound),
    );
  });
}
