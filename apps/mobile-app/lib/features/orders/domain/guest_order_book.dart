import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/features/orders/domain/mvp_order_models.dart';

/// An order placed on this device without an account.
class GuestOrder {
  const GuestOrder({
    required this.id,
    required this.sessionId,
    required this.placedAt,
    this.code,
    this.total,
  });
  factory GuestOrder.fromJson(Map<String, dynamic> json) => GuestOrder(
    id: json['id'] as String,
    sessionId: json['session_id'] as String,
    placedAt: DateTime.parse(json['placed_at'] as String),
    code: json['code'] as String?,
    total: switch (json['total']) {
      final int units => Money.vnd(units),
      _ => null,
    },
  );
  final String id, sessionId;
  final DateTime placedAt;

  /// Known once the order has been read from the service.
  final String? code;
  final Money? total;
  Map<String, dynamic> toJson() => {
    'id': id,
    'session_id': sessionId,
    'placed_at': placedAt.toUtc().toIso8601String(),
    'code': code,
    'total': total?.units.toInt(),
  };
}

/// The services cannot list a visitor's orders, so the device remembers them.
/// Each order itself is still read under the session that placed it.
class GuestOrderBook extends ChangeNotifier {
  /// Without [storage] the orders last as long as the app runs.
  GuestOrderBook({
    required this._sessionId,
    String scope = '',
    this._storage,
    Listenable? sessionChanges,
  }) : _key = 'oma_guest_orders_v1_${base64Url.encode(utf8.encode(scope))}' {
    // Which orders can be opened depends on the session.
    sessionChanges?.addListener(notifyListeners);
  }
  final String? Function() _sessionId;
  final FlutterSecureStorage? _storage;
  final String _key;
  static const _limit = 20;
  List<GuestOrder> _orders = const [];
  Future<void>? _loading;
  Future<void> _writing = Future.value();

  /// Newest first.
  List<GuestOrder> get orders => _orders;
  bool contains(String id) => _orders.any((order) => order.id == id);

  /// Whether the session that placed the order is still the current one.
  bool canOpen(GuestOrder order) => order.sessionId == _sessionId();

  Future<void> load() => _loading ??= _load();
  Future<void> _load() async {
    try {
      final raw = await _storage?.read(key: _key);
      if (raw == null) return;
      _orders = List.unmodifiable(
        (jsonDecode(raw) as List).map(
          (row) => GuestOrder.fromJson(Map<String, dynamic>.from(row as Map)),
        ),
      );
      notifyListeners();
    } catch (_) {
      // Losing this list is inconvenient; it must not stop a purchase.
    }
  }

  /// Whether [id] is new to the list.
  Future<bool> record(String id) async {
    await load();
    final session = _sessionId();
    if (session == null || contains(id)) return false;
    await _save([
      GuestOrder(id: id, sessionId: session, placedAt: DateTime.now()),
      ..._orders.take(_limit - 1),
    ]);
    return true;
  }

  /// Adds what the service says about an order that is already listed.
  Future<void> describe(MvpOrder order) async {
    final known = _orders.where((entry) => entry.id == order.id).firstOrNull;
    if (known == null || known.code == order.code) return;
    await _save([
      for (final entry in _orders)
        entry.id != order.id
            ? entry
            : GuestOrder(
                id: order.id,
                sessionId: entry.sessionId,
                placedAt: order.createdAt,
                code: order.code,
                total: order.total,
              ),
    ]);
  }

  Future<void> _save(List<GuestOrder> orders) {
    _orders = List.unmodifiable(orders);
    notifyListeners();
    final value = jsonEncode([for (final order in orders) order.toJson()]);
    return _writing = _writing.then((_) async {
      try {
        await _storage?.write(key: _key, value: value);
      } catch (_) {
        // Kept in memory until the app closes.
      }
    });
  }
}

/// What the screens need to let a visitor buy without an account.
class GuestPurchase {
  const GuestPurchase({
    required this.orders,
    required this.owner,
    required this.sessionChanges,
    required this.load,
  });
  final GuestOrderBook orders;

  /// Keeps the pending checkout of one guest session apart from the next one.
  final String Function() owner;
  final Listenable sessionChanges;

  /// Reads the session and the orders kept on this device.
  final Future<void> Function() load;
}
