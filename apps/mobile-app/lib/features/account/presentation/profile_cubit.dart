import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/account/domain/customer_account_repository.dart';
import 'package:mobile_app/features/auth/domain/auth_validation.dart';
import 'package:mobile_app/core/error/failures.dart';

class ProfileState extends Equatable {
  const ProfileState({
    this.loading = true,
    this.saving = false,
    this.profile,
    this.message,
    this.saved = false,
    this.errors = const {},
    this.conflict = false,
    this.activated = false,
  });
  final bool loading;
  final bool saving;
  final CustomerProfile? profile;
  final String? message;
  final bool saved;
  final Map<String, String> errors;
  final bool conflict;
  final bool activated;
  @override
  List<Object?> get props => [
    loading,
    saving,
    profile,
    message,
    saved,
    errors,
    conflict,
    activated,
  ];
}

class ProfileCubit extends Cubit<ProfileState> {
  ProfileCubit(this._repository) : super(const ProfileState());
  final CustomerAccountRepository _repository;

  // The Profile service validates with the same patterns but answers in English.
  static final _phone = RegExp(r'^(0[35789][0-9]{8}|\+[1-9][0-9]{7,14})$');
  static const _fieldMessages = {
    'full_name': 'Vui lòng nhập họ và tên (tối đa 150 ký tự).',
    'phone_number':
        'Vui lòng nhập số di động 10 số, bắt đầu bằng 03, 05, 07, 08 hoặc 09.',
  };
  Future<void> load() async {
    emit(const ProfileState());
    try {
      final profile = await _repository.profile();
      if (!isClosed) emit(ProfileState(loading: false, profile: profile));
    } catch (error) {
      if (!isClosed) {
        emit(ProfileState(loading: false, message: _message(error)));
      }
    }
  }

  Future<void> save(String name, String email, {String phone = ''}) async {
    if (state.saving || state.loading || state.profile == null) return;
    final profile = state.profile!;
    final phoneNumber = phone.replaceAll(RegExp(r'[\s()-]'), '');
    final errors = <String, String>{
      if (name.trim().isEmpty) 'full_name': _fieldMessages['full_name']!,
      if (profile.phoneEditable && !_phone.hasMatch(phoneNumber))
        'phone_number': _fieldMessages['phone_number']!,
      if (!profile.phoneEditable && !AuthValidation.email(email))
        'email': 'Vui lòng nhập email hợp lệ.',
    };
    if (errors.isNotEmpty) {
      emit(ProfileState(loading: false, profile: profile, errors: errors));
      return;
    }
    emit(ProfileState(loading: false, saving: true, profile: profile));
    try {
      final result = await _repository.updateProfile(
        name.trim(),
        email.trim(),
        phoneNumber: phoneNumber,
        version: profile.version,
      );
      final activated =
          profile.pendingVerification && !result.pendingVerification;
      if (!isClosed) {
        emit(
          ProfileState(
            loading: false,
            profile: result,
            saved: true,
            activated: activated,
            message: activated
                ? 'Hồ sơ đã được cập nhật. Tài khoản đã được kích hoạt và có thể mua hàng.'
                : 'Hồ sơ Tri Kỷ đã được cập nhật.',
          ),
        );
      }
    } catch (error) {
      if (!isClosed) {
        emit(
          ProfileState(
            loading: false,
            profile: profile,
            message: _message(error),
            conflict:
                error is ApiException &&
                error.failure.kind == FailureKind.conflict,
            errors: error is ApiException
                ? {
                    for (final MapEntry(:key, :value)
                        in error.failure.fieldErrors.entries)
                      key: _fieldMessages[key] ?? value,
                  }
                : const {},
          ),
        );
      }
    }
  }

  String _message(Object error) => error is ApiException
      ? error.failure.message
      : 'Chưa thể xử lý hồ sơ. Vui lòng thử lại.';
}
