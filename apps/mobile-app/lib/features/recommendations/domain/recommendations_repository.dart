import 'package:equatable/equatable.dart';
import 'package:mobile_app/core/models/money.dart';

enum RecommendationPlacement {
  home('home'),
  productDetail('product_detail'),
  cart('cart');

  const RecommendationPlacement(this.code);
  final String code;
}

class RecommendedProduct extends Equatable {
  const RecommendedProduct({
    required this.id,
    required this.name,
    required this.price,
    this.imageUrl = '',
  });
  final String id;
  final String name;
  final Money price;
  final String imageUrl;
  @override
  List<Object?> get props => [id, name, price, imageUrl];
}

abstract interface class RecommendationsRepository {
  Future<List<RecommendedProduct>> list(
    RecommendationPlacement placement, {
    String? productId,
    List<String> skuCodes = const [],
  });
}
