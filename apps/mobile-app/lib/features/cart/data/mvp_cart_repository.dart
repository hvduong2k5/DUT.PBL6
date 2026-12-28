import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_client.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/cart/domain/cart_models.dart';
import 'package:mobile_app/features/cart/domain/cart_repository.dart';
import 'package:mobile_app/features/catalog/data/rest_catalog_remote_data_source.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';

/// The MVP cart uses integer VND and an explicit revision on every mutation.
class MvpCartRepository implements CartRepository {
  /// The catalog takes no guest credential, so a guest cart reads products
  /// through its own [catalog] client.
  MvpCartRepository(this.client, {ApiClient? catalog})
    : _products = catalog ?? client,
      _catalog = RestCatalogRemoteDataSource(catalog ?? client);
  final ApiClient _products;
  final RestCatalogRemoteDataSource _catalog;

  /// SKU to product id. It never changes, so each SKU is searched once.
  final _productIds = <String, String>{};
  final ApiClient client;
  Future<int> _revision() async =>
      (await client.getJson('/api/v1/cart'))['revision'] as int;
  @override
  Future<Cart> getCart() async => _cart(await client.getJson('/api/v1/cart'));
  @override
  Future<Cart> add(
    Product product,
    ProductVariant variant,
    int quantity,
  ) async {
    final revision = await _revision();
    return _cart(
      await client.postJson(
        '/api/v1/cart/items',
        data: {
          'sku_code': variant.sku,
          'quantity': quantity,
          'revision': revision,
        },
      ),
    );
  }

  @override
  Future<Cart> update(String itemId, int quantity) async {
    if (quantity <= 0) return remove(itemId);
    final revision = await _revision();
    return _cart(
      await client.putJson(
        '/api/v1/cart/items/${Uri.encodeComponent(itemId)}',
        data: {'quantity': quantity, 'revision': revision},
      ),
    );
  }

  @override
  Future<Cart> remove(String itemId) async {
    final revision = await _revision();
    await client.deleteVoid(
      '/api/v1/cart/items/${Uri.encodeComponent(itemId)}',
      headers: {'If-Match': '"$revision"'},
    );
    return getCart();
  }

  @override
  Future<Cart> clear() async {
    var current = await client.getJson('/api/v1/cart');
    final original = List<Map<String, dynamic>>.from(
      (current['items'] as List).map(
        (item) => Map<String, dynamic>.from(item as Map),
      ),
    );
    // Order only exposes line deletion (204), not DELETE /cart. Stop on a
    // conflict; never replay a write or pretend a partial clear was atomic.
    for (final item in original) {
      final id = (item['item_id'] as String?) ?? item['sku_code'] as String;
      final revision = current['revision'] as int;
      await client.deleteVoid(
        '/api/v1/cart/items/${Uri.encodeComponent(id)}',
        headers: {'If-Match': '"$revision"'},
      );
      current = await client.getJson('/api/v1/cart');
    }
    return _cart(current);
  }

  /// Null once the product is off sale: the line stays so it can be removed.
  Future<Map<String, dynamic>?> _variant(String sku) async {
    try {
      final response = await _products.getJson(
        '/api/v1/products/variants/${Uri.encodeComponent(sku)}',
      );
      return Map<String, dynamic>.from(response['variant'] as Map);
    } on ApiException catch (error) {
      if (error.failure.kind == FailureKind.notFound) return null;
      rethrow;
    }
  }

  /// The cart names only a SKU. Search finds its product, and only the product
  /// detail carries the stock number and the photo.
  Future<(Product, ProductVariant)?> _listing(String sku) async {
    try {
      final known = _productIds[sku];
      final ids = known != null
          ? [known]
          : (await _catalog.productPage(
              query: sku,
              pageSize: 5,
            )).items.map((product) => product.id);
      for (final id in ids) {
        final product = await _catalog.product(id);
        final variant = product.variants
            .where((variant) => variant.sku == sku)
            .firstOrNull;
        if (variant == null) continue;
        _productIds[sku] = id;
        return (product, variant);
      }
    } catch (_) {
      // The variant endpoint below still prices the line, without its stock.
    }
    return null;
  }

  Future<Cart> _cart(Map<String, dynamic> data) async => Cart(
    id: 'CART-MVP',
    items: await Future.wait([
      for (final item in data['items'] as List)
        _line(Map<String, dynamic>.from(item as Map)),
    ]),
  );

  Future<CartLine> _line(Map<String, dynamic> item) async {
    final sku = item['sku_code'] as String;
    final itemId = (item['item_id'] as String?) ?? sku;
    final quantity = item['quantity'] as int;
    if (await _listing(sku) case (final product, final variant)?) {
      return CartLine(
        itemId: itemId,
        product: product,
        variant: variant,
        quantity: quantity,
      );
    }
    final view = await _variant(sku);
    final price = view == null
        ? Money.vnd(item['unit_price'] as int? ?? 0)
        : Money.fromJson(Map<String, dynamic>.from(view['price'] as Map));
    final stock = (view?['stock_available'] as num?)?.toInt() ?? 0;
    final stockKnown =
        view == null ||
        view['stock_available'] != null ||
        view['stock_status'] == 'OUT_OF_STOCK';
    final variantName = view?['name'] as String? ?? sku;
    final variant = ProductVariant(
      id: sku,
      sku: sku,
      name: variantName,
      price: price,
      stock: stock,
      stockKnown: stockKnown,
    );
    final product = Product(
      id: sku,
      name: (item['product_name'] as String?) ?? variantName,
      slug: sku,
      summary: '',
      imageUrl: '',
      price: price,
      ocopStars: 0,
      category: '',
      inStock: stock > 0,
      stockKnown: stockKnown,
      variants: [variant],
    );
    return CartLine(
      itemId: itemId,
      product: product,
      variant: variant,
      quantity: quantity,
    );
  }
}
