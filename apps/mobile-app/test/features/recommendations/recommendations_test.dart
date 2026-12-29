import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/app_features.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/catalog/data/mock_catalog_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';
import 'package:mobile_app/features/recommendations/data/recommendations_repositories.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';

import '../../support/fake_api.dart';

const _path = '/api/v1/ai/recommendations';

class _Catalog extends MockCatalogRepository {
  _Catalog(this.images);
  final Map<String, String> images;
  @override
  Future<Product> product(String id) async {
    final image = images[id];
    if (image == null) throw StateError('No product $id');
    return Product(
      id: id,
      name: id,
      slug: id,
      summary: '',
      imageUrl: image,
      price: Money.vnd(1),
      ocopStars: 0,
      category: '',
      inStock: true,
      variants: const [],
    );
  }
}

Map<String, Object?> _item(String id, {Object? price = 85000}) => {
  'id': id,
  'sku': 'SKU-$id',
  'name': 'Sản phẩm $id',
  'price_vnd': price,
  'description': 'Mô tả',
};

void main() {
  tearDown(() => AppFeatures.current = const AppFeatures.all());

  test('each placement sends only the context the contract names', () async {
    final api = FakeApi((_) => const FakeReply({'items': <Object?>[]}));
    final repository = RestRecommendationsRepository(
      api.client,
      _Catalog(const {}),
    );
    await repository.list(RecommendationPlacement.home);
    await repository.list(
      RecommendationPlacement.productDetail,
      productId: 'p-1',
    );
    await repository.list(
      RecommendationPlacement.cart,
      skuCodes: ['MX-500', 'SKU-1'],
    );
    expect(api.requests.map((r) => r.path).toSet(), {_path});
    expect(api.requests.map((r) => r.queryParameters), [
      {'placement': 'home'},
      {'placement': 'product_detail', 'product_id': 'p-1'},
      {'placement': 'cart', 'sku_codes': 'MX-500,SKU-1'},
    ]);
  });

  test(
    'items take their photo from the catalog and survive its failure',
    () async {
      final api = FakeApi(
        (_) => FakeReply({
          'items': [_item('a'), _item('b')],
        }),
      );
      final items = await RestRecommendationsRepository(
        api.client,
        _Catalog(const {'a': 'https://img.test/a.webp'}),
      ).list(RecommendationPlacement.home);
      expect(items, [
        RecommendedProduct(
          id: 'a',
          name: 'Sản phẩm a',
          price: Money.vnd(85000),
          imageUrl: 'https://img.test/a.webp',
        ),
        RecommendedProduct(
          id: 'b',
          name: 'Sản phẩm b',
          price: Money.vnd(85000),
        ),
      ]);
    },
  );

  test('an item without an id or a positive price is left out', () async {
    final api = FakeApi(
      (_) => FakeReply({
        'items': [
          _item(''),
          _item('free', price: 0),
          _item('text', price: '85000'),
          'broken',
          _item('ok'),
        ],
      }),
    );
    final items = await RestRecommendationsRepository(
      api.client,
      _Catalog(const {}),
    ).list(RecommendationPlacement.home);
    expect(items.map((item) => item.id), ['ok']);
  });

  test('a gateway failure reaches the caller', () {
    final api = FakeApi((_) => const FakeReply({}, 503));
    expect(
      RestRecommendationsRepository(
        api.client,
        _Catalog(const {}),
      ).list(RecommendationPlacement.home),
      throwsA(isA<ApiException>()),
    );
  });

  test('sample data never suggests the open product or cart lines', () async {
    final repository = MockRecommendationsRepository(MockCatalogRepository());
    final related = await repository.list(
      RecommendationPlacement.productDetail,
      productId: 'PROD-MX-GION-500',
    );
    expect(related, isNotEmpty);
    expect(related.map((p) => p.id), isNot(contains('PROD-MX-GION-500')));
    final cart = await repository.list(
      RecommendationPlacement.cart,
      skuCodes: ['MX-DEO-300G'],
    );
    expect(cart, isNotEmpty);
    expect(cart.map((p) => p.id), isNot(contains('PROD-MX-DEO-300')));
  });

  for (final scale in [1.0, 1.6]) {
    testWidgets('product page opens a related product at scale $scale', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(360, 800);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await tester.pumpWidget(
        OmaApp(
          initialLocation: '/product/PROD-MX-GION-500',
          dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
        ),
      );
      await tester.pumpAndSettle();
      final card = find.byKey(const Key('recommendation-PROD-MX-DEO-300'));
      await tester.scrollUntilVisible(
        card,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Sản phẩm tương tự'), findsOneWidget);
      await tester.ensureVisible(card);
      await tester.pumpAndSettle();
      await tester.tap(card);
      await tester.pumpAndSettle();
      expect(find.text('Mè Xửng Dẻo Cung Đình'), findsWidgets);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('home and a filled cart show their rail', (tester) async {
    final dependencies = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.runAsync(() async {
      final product = await dependencies.catalogRepository.product(
        'PROD-MX-GION-500',
      );
      await dependencies.cartRepository.add(product, product.variants.first, 1);
    });
    for (final (location, title) in [
      ('/', 'Gợi ý cho bạn'),
      ('/cart', 'Gợi ý thêm cho bạn'),
    ]) {
      await tester.pumpWidget(
        OmaApp(
          key: ValueKey(location),
          initialLocation: location,
          dependencies: dependencies,
        ),
      );
      await tester.pumpAndSettle();
      // Settle after each drag: the rail loads only once it is near.
      for (var i = 0; i < 20 && find.text(title).evaluate().isEmpty; i++) {
        await tester.drag(find.byType(ListView).first, const Offset(0, -300));
        await tester.pumpAndSettle();
      }
      expect(find.text(title), findsOneWidget);
    }
  });

  testWidgets('a switched-off feature leaves no rail behind', (tester) async {
    AppFeatures.current = const AppFeatures.only({});
    await tester.pumpWidget(
      OmaApp(
        initialLocation: '/product/PROD-MX-GION-500',
        dependencies: RepositoryFactory.create(mode: DataSourceMode.mock),
      ),
    );
    await tester.pumpAndSettle();
    await tester.drag(find.byType(Scrollable).first, const Offset(0, -4000));
    await tester.pumpAndSettle();
    expect(find.text('Sản phẩm tương tự'), findsNothing);
  });
}
