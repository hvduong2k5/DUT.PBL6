import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Features whose routes the gateway serves
/// (`services/api-gateway/config/kong.yml`).
const _ready = {
  'FEATURE_PROMOTIONS',
  'FEATURE_LOYALTY',
  'FEATURE_RETURNS',
  'FEATURE_RETURN_OPTIONS',
  'FEATURE_RETURN_INTAKE_HISTORY',
  'FEATURE_RETURN_CREATE',
  'FEATURE_RETURN_EXCHANGE',
  'FEATURE_SUPPORT',
  'FEATURE_TRACE',
  'FEATURE_RECOMMENDATIONS',
  'FEATURE_AI_CHAT',
  'FEATURE_ARTICLES',
};

/// Features no service implements yet.
const _waiting = {
  'FEATURE_REVIEWS',
  'FEATURE_B2B',
  'FEATURE_GUEST_ORDER_LOOKUP',
};

Map<String, String> _features(String name) => {
  for (final entry
      in (jsonDecode(File('config/$name.json').readAsStringSync()) as Map)
          .entries)
    if ((entry.key as String).startsWith('FEATURE_'))
      entry.key as String: entry.value as String,
};

void main() {
  for (final name in ['backend', 'real-api', 'team-gateway']) {
    test('$name turns on what the backend serves, and says what waits', () {
      expect(_features(name), {
        for (final key in _ready) key: 'true',
        for (final key in _waiting) key: 'false',
      });
    });
  }

  test('sample data needs no feature switch', () {
    expect(_features('mock'), isEmpty);
  });

  test('every switch in the config files exists in the app', () {
    final source = File('lib/core/config/app_features.dart').readAsStringSync();
    expect(
      RegExp(
        r"'(FEATURE_[A-Z0-9_]+)'",
      ).allMatches(source).map((match) => match.group(1)).toSet(),
      {..._ready, ..._waiting},
    );
  });
}
