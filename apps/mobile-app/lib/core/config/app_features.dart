import 'package:mobile_app/core/config/app_config.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';

/// Customer features that depend on what the gateway routes
/// (`services/api-gateway/config/kong.yml`).
///
/// With real data (`DATA_SOURCE=backend`/`mockoon`) they are off unless turned
/// on with `--dart-define=FEATURE_<NAME>=true`. The backend profiles in
/// `config/` turn on the ones the backend serves.
/// Mock mode keeps them on for local UI work and tests.
enum AppFeature {
  promotions('Ưu đãi'),
  loyalty('Ví điểm & đặc quyền'),
  returns('Đổi trả & hậu mãi'),
  reviews('Đánh giá sản phẩm'),
  support('Hỗ trợ khách hàng'),
  trace('Truy xuất nguồn gốc'),
  b2b('Quà biếu doanh nghiệp'),
  guestOrderLookup('Tra cứu đơn khách'),
  recommendations('Gợi ý sản phẩm'),
  aiChat('Trợ lý Gói Huế'),
  articles('Bài viết'),
  returnOptions('Chuẩn bị yêu cầu trả hàng'),
  returnIntakeHistory('Tra cứu yêu cầu trả hàng'),
  returnCreate('Tạo yêu cầu trả hàng mới'),
  returnExchange('Đổi cùng sản phẩm');

  const AppFeature(this.label);
  final String label;
}

class AppFeatures {
  const AppFeatures.all() : _enabled = null;
  const AppFeatures.only(Set<AppFeature> enabled) : _enabled = enabled;

  /// `null` means every feature is on.
  final Set<AppFeature>? _enabled;

  /// Parent switches, the same as the `CARE_*` ones of the web storefront.
  static const _requires = <AppFeature, Set<AppFeature>>{
    AppFeature.returnOptions: {AppFeature.returns},
    AppFeature.returnIntakeHistory: {AppFeature.returns},
    AppFeature.returnCreate: {
      AppFeature.returnOptions,
      AppFeature.returnIntakeHistory,
    },
    AppFeature.returnExchange: {AppFeature.returnCreate},
  };

  bool enabled(AppFeature feature) =>
      (_enabled == null || _enabled.contains(feature)) &&
      (_requires[feature] ?? const {}).every(enabled);

  static const _defines = <AppFeature, bool>{
    AppFeature.promotions: bool.fromEnvironment('FEATURE_PROMOTIONS'),
    AppFeature.loyalty: bool.fromEnvironment('FEATURE_LOYALTY'),
    AppFeature.returns: bool.fromEnvironment('FEATURE_RETURNS'),
    AppFeature.reviews: bool.fromEnvironment('FEATURE_REVIEWS'),
    AppFeature.support: bool.fromEnvironment('FEATURE_SUPPORT'),
    AppFeature.trace: bool.fromEnvironment('FEATURE_TRACE'),
    AppFeature.b2b: bool.fromEnvironment('FEATURE_B2B'),
    AppFeature.guestOrderLookup: bool.fromEnvironment(
      'FEATURE_GUEST_ORDER_LOOKUP',
    ),
    AppFeature.recommendations: bool.fromEnvironment('FEATURE_RECOMMENDATIONS'),
    AppFeature.aiChat: bool.fromEnvironment('FEATURE_AI_CHAT'),
    AppFeature.articles: bool.fromEnvironment('FEATURE_ARTICLES'),
    AppFeature.returnOptions: bool.fromEnvironment('FEATURE_RETURN_OPTIONS'),
    AppFeature.returnIntakeHistory: bool.fromEnvironment(
      'FEATURE_RETURN_INTAKE_HISTORY',
    ),
    AppFeature.returnCreate: bool.fromEnvironment('FEATURE_RETURN_CREATE'),
    AppFeature.returnExchange: bool.fromEnvironment('FEATURE_RETURN_EXCHANGE'),
  };

  static AppFeatures resolve(
    DataSourceMode mode, {
    Map<AppFeature, bool> defines = _defines,
  }) => mode.isRemote
      ? AppFeatures.only({
          for (final entry in defines.entries)
            if (entry.value) entry.key,
        })
      : const AppFeatures.all();

  static AppFeatures current = resolve(AppConfig.dataSourceMode);

  /// Which gated feature owns a route path, if any.
  static AppFeature? forPath(String path) {
    bool under(String prefix) => path == prefix || path.startsWith('$prefix/');
    if (under('/promotions')) return AppFeature.promotions;
    if (under('/account/loyalty')) return AppFeature.loyalty;
    if (under('/after-sales/create')) return AppFeature.returnCreate;
    if (under('/after-sales/prepare')) return AppFeature.returnOptions;
    if (under('/after-sales/intakes')) return AppFeature.returnIntakeHistory;
    if (under('/after-sales') ||
        RegExp(r'^/orders/[^/]+/after-sales(/|$)').hasMatch(path)) {
      return AppFeature.returns;
    }
    if (under('/support')) return AppFeature.support;
    if (under('/trace')) return AppFeature.trace;
    if (under('/b2b')) return AppFeature.b2b;
    if (under('/track-order')) return AppFeature.guestOrderLookup;
    if (under('/assistant')) return AppFeature.aiChat;
    if (under('/articles')) return AppFeature.articles;
    return null;
  }
}
