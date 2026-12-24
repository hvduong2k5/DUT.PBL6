import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/guest_fallback.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';
import 'package:mobile_app/features/recommendations/domain/recommendations_repository.dart';

class RestRecommendationsRepository implements RecommendationsRepository {
  RestRecommendationsRepository(
    this._client,
    this._catalog, {
    GuestFallback? access,
  }) : _access = access ?? GuestFallback(() => null);
  final ApiClient _client;
  final CatalogRepository _catalog;
  final GuestFallback _access;

  @override
  Future<List<RecommendedProduct>> list(
    RecommendationPlacement placement, {
    String? productId,
    List<String> skuCodes = const [],
  }) async {
    final json = await _access.run(
      (anonymous) => _client.getJson(
        '/api/v1/ai/recommendations',
        query: {
          'placement': placement.code,
          'product_id': ?productId,
          if (skuCodes.isNotEmpty) 'sku_codes': skuCodes.join(','),
        },
        anonymous: anonymous,
      ),
    );
    final items = json['items'];
    if (items is! List) throw const FormatException('Expected items');
    return Future.wait([
      for (final item in items)
        if (item case {
          'id': final String id,
          'name': final String name,
          'price_vnd': final int price,
        } when id.isNotEmpty && name.isNotEmpty && price > 0)
          _withImage(id, name, price),
    ]);
  }

  /// The endpoint returns no photo, so it comes from the catalog detail.
  Future<RecommendedProduct> _withImage(
    String id,
    String name,
    int price,
  ) async {
    var image = '';
    try {
      image = (await _catalog.product(id)).imageUrl;
    } catch (_) {
      // The card keeps its placeholder; the suggestion itself is still valid.
    }
    return RecommendedProduct(
      id: id,
      name: name,
      price: Money.vnd(price),
      imageUrl: image,
    );
  }
}

class MockRecommendationsRepository implements RecommendationsRepository {
  const MockRecommendationsRepository(this._catalog);
  final CatalogRepository _catalog;

  @override
  Future<List<RecommendedProduct>> list(
    RecommendationPlacement placement, {
    String? productId,
    List<String> skuCodes = const [],
  }) async => [
    for (final product in await _catalog.products())
      if (product.id != productId &&
          !product.variants.any((variant) => skuCodes.contains(variant.sku)))
        RecommendedProduct(
          id: product.id,
          name: product.name,
          price: product.price,
          imageUrl: product.imageUrl,
        ),
  ];
}
