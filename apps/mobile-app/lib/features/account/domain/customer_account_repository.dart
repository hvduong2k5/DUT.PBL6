import 'package:equatable/equatable.dart';
import 'package:mobile_app/features/auth/domain/auth_models.dart';

class CustomerProfile extends Equatable {
  const CustomerProfile({
    required this.user,
    this.avatarUrl = '',
    this.version,
    this.status = 'ACTIVE',
  });
  factory CustomerProfile.fromJson(Map<String, dynamic> json) =>
      CustomerProfile(
        user: AuthUser.fromJson(json),
        avatarUrl: json['avatar_url'] as String? ?? '',
        version: json['version'] as int?,
        status: json['status'] as String? ?? 'ACTIVE',
      );
  final AuthUser user;
  final String avatarUrl;

  /// Set by the Profile service, which accepts a new phone but not a new email.
  /// Accounts without it sign in by phone, so only their email can change.
  final int? version;
  final String status;
  bool get phoneEditable => version != null;
  bool get pendingVerification => status == 'PENDING_VERIFICATION';
  @override
  List<Object?> get props => [user, avatarUrl, version, status];
}

class LoyaltyOverview extends Equatable {
  const LoyaltyOverview({
    required this.customerId,
    required this.points,
    required this.tier,
    required this.vndRate,
  });
  factory LoyaltyOverview.fromJson(Map<String, dynamic> json) =>
      LoyaltyOverview(
        customerId: json['customer_id'] as String,
        points: json['current_points'] as int,
        tier: json['tier'] as String,
        vndRate: json['points_to_vnd_rate'] as int,
      );
  final String customerId;
  final int points;
  final String tier;
  final int vndRate;
  String get tierLabel => switch (tier) {
    'BRONZE' => 'Đồng',
    'SILVER' => 'Bạc',
    'GOLD' => 'Vàng',
    'DIAMOND' => 'Kim Cương',
    _ => tier,
  };
  @override
  List<Object?> get props => [customerId, points, tier, vndRate];
}

abstract interface class CustomerAccountRepository {
  Future<CustomerProfile> profile();
  Future<CustomerProfile> updateProfile(
    String fullName,
    String email, {
    String phoneNumber = '',
    int? version,
  });
  Future<LoyaltyOverview> loyalty();
}
