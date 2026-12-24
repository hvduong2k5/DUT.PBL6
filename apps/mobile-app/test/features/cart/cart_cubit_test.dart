import 'package:bloc_test/bloc_test.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/features/cart/data/in_memory_cart_repository.dart';
import 'package:mobile_app/features/cart/presentation/cart_cubit.dart';
import 'package:mobile_app/features/catalog/data/mock_catalog_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_models.dart';

void main() {
  late InMemoryCartRepository repository;
  setUp(() => repository = InMemoryCartRepository());

  test('add, update, and remove keep guest cart totals correct', () async {
    final product = await MockCatalogRepository().product('PROD-MX-GION-500');
    final cubit = CartCubit(repository);
    await cubit.add(product, product.variants.first, quantity: 2);
    expect(cubit.state.cart.totalItems, 2);
    final line = cubit.state.cart.items.single;
    await cubit.update(line.itemId, 3);
    expect(cubit.state.cart.subtotal, product.price.times(3));
    await cubit.remove(line.itemId);
    expect(cubit.state.cart.items, isEmpty);
    await cubit.close();
  });

  test('stock bounds cumulative adds and direct updates', () async {
    final product = await MockCatalogRepository().product('PROD-MX-GION-500');
    final cubit = CartCubit(repository);
    addTearDown(cubit.close);
    ProductVariant sku(int stock, {bool known = true}) => ProductVariant(
      id: 'variant',
      sku: 'SKU-3',
      name: 'Test',
      price: product.price,
      stock: stock,
      stockKnown: known,
    );
    expect(await cubit.add(product, sku(0)), isFalse);
    expect(await cubit.add(product, sku(5, known: false)), isFalse);
    expect(await cubit.add(product, sku(3), quantity: 2), isTrue);
    expect(await cubit.add(product, sku(3), quantity: 2), isFalse);
    final id = cubit.state.cart.items.single.itemId;
    expect(await cubit.update(id, 4), isFalse);
    expect(await cubit.update(id, 3), isTrue);
    expect(cubit.state.cart.items.single.canIncrease, isFalse);
    expect(await cubit.update(id, 2), isTrue);
  });

  test('unknown stock permits reduction but not an increase', () async {
    final product = await MockCatalogRepository().product('PROD-MX-GION-500');
    final variant = ProductVariant(
      id: 'sync',
      sku: 'SYNC',
      name: 'Sync',
      price: product.price,
      stock: 0,
      stockKnown: false,
    );
    await repository.add(product, variant, 2);
    final cubit = CartCubit(repository);
    addTearDown(cubit.close);
    await cubit.load();
    final id = cubit.state.cart.items.single.itemId;
    expect(cubit.state.selectedIds, contains(id));
    expect(await cubit.update(id, 3), isFalse);
    expect(await cubit.update(id, 1), isTrue);
  });

  test('a line above current stock can be reduced until eligible', () async {
    final product = await MockCatalogRepository().product('PROD-MX-GION-500');
    final variant = ProductVariant(
      id: 'low',
      sku: 'LOW',
      name: 'Low',
      price: product.price,
      stock: 2,
    );
    await repository.add(product, variant, 4);
    final cubit = CartCubit(repository);
    addTearDown(cubit.close);
    await cubit.load();
    final id = cubit.state.cart.items.single.itemId;
    expect(cubit.state.availableIds, isEmpty);
    expect(await cubit.update(id, 3), isTrue);
    expect(await cubit.update(id, 2), isTrue);
    expect(cubit.state.availableIds, contains(id));
    expect(cubit.state.selectedIds, contains(id));
  });

  blocTest<CartCubit, CartState>(
    'loads an empty cart',
    build: () => CartCubit(repository),
    act: (cubit) => cubit.load(),
    expect: () => [
      isA<CartState>().having(
        (state) => state.status,
        'loading',
        CartStatus.loading,
      ),
      isA<CartState>().having(
        (state) => state.status,
        'success',
        CartStatus.success,
      ),
    ],
  );
}
