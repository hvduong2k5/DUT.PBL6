import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/theme/app_theme.dart';
import 'package:mobile_app/core/theme/heritage_tokens.dart';

void main() {
  test('sample customers have tickets to open; guests have none', () async {
    final d = RepositoryFactory.create(mode: DataSourceMode.mock);
    expect((await d.supportRepository.tickets()).items, isEmpty);
    await d.authRepository.login(
      phoneNumber: '0905123456',
      password: 'local-fixture',
    );
    final items = (await d.supportRepository.tickets()).items;
    expect(items.map((t) => t.number), ['TK-MAU-0001', 'TK-MAU-0002']);
    final open = await d.supportRepository.ticket(items.first.id);
    expect(open.canReply, isTrue);
    expect(open.messages.map((m) => m.role), ['CUSTOMER', 'STAFF']);
    final closed = await d.supportRepository.ticket(items.last.id);
    expect(closed.canReply, isFalse);
  });

  Future<void> openApp(WidgetTester tester, String location) async {
    final d = RepositoryFactory.create(mode: DataSourceMode.mock);
    await tester.runAsync(
      () => d.authRepository.login(
        phoneNumber: '0905123456',
        password: 'local-fixture',
      ),
    );
    await tester.pumpWidget(OmaApp(initialLocation: location, dependencies: d));
    await tester.pumpAndSettle();
  }

  testWidgets('the account menu leads to the sample tickets', (tester) async {
    await openApp(tester, '/account');
    final row = find.text('Hỗ trợ');
    await tester.scrollUntilVisible(
      row,
      150,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.text('Cách bảo quản mè xửng khi đi xa'), findsOneWidget);
  });

  testWidgets('opening the list directly still shows the tickets', (
    tester,
  ) async {
    await openApp(tester, '/support/tickets');
    expect(find.text('Cách bảo quản mè xửng khi đi xa'), findsOneWidget);
  });

  testWidgets('the floating action follows the heritage kit', (tester) async {
    late FloatingActionButtonThemeData style;
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.light,
        home: Builder(
          builder: (context) {
            style = Theme.of(context).floatingActionButtonTheme;
            return const SizedBox();
          },
        ),
      ),
    );
    expect(style.backgroundColor, HeritageColors.nauDam);
    expect(style.foregroundColor, HeritageColors.kem);
    expect(style.shape, isA<RoundedRectangleBorder>());
  });
}
