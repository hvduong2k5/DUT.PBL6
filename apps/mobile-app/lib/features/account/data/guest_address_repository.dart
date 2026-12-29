import 'package:mobile_app/features/account/domain/address.dart';
import 'package:mobile_app/features/account/domain/address_repository.dart';

/// The delivery address a visitor typed. It is personal data without an
/// account, so it stays in memory and goes out only with a quote.
class GuestAddressRepository implements AddressRepository {
  Address? _address;
  @override
  Future<List<Address>> addresses() async => [?_address];
  @override
  Future<void> save(Address address) async => _address = address;
  @override
  Future<void> delete(String id) async => _address = null;
  @override
  Future<void> setDefault(String id) async {}
}

/// Sends each call to the visitor's or the customer's addresses.
class ShopperAddressRepository implements AddressRepository {
  const ShopperAddressRepository({
    required this._customer,
    required this._guest,
    required this._signedIn,
  });
  final AddressRepository _customer, _guest;
  final bool Function() _signedIn;
  AddressRepository get _current => _signedIn() ? _customer : _guest;
  @override
  Future<List<Address>> addresses() => _current.addresses();
  @override
  Future<void> save(Address address) => _current.save(address);
  @override
  Future<void> delete(String id) => _current.delete(id);
  @override
  Future<void> setDefault(String id) => _current.setDefault(id);
}
