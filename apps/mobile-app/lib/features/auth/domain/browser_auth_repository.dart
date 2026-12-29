import 'auth_models.dart';

/// Accounts whose signed-in owner can replace their own password.
abstract interface class PasswordChangeRepository {
  Future<void> changePassword({
    required String currentPassword,
    required String newPassword,
  });
}

abstract interface class BrowserAuthRepository
    implements PasswordChangeRepository {
  Set<String> get providers;
  Future<AuthSession> signIn({String? provider});
  Future<AuthSession> signInWithPassword({
    required String email,
    required String password,
  });
  Future<void> registerCustomer({
    required String firstName,
    required String lastName,
    required String email,
    required String password,
    required String idempotencyKey,
  });
}
