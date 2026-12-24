import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/app/app.dart';
import 'package:mobile_app/app/app_dependencies.dart';
import 'package:mobile_app/core/config/data_source_mode.dart';
import 'package:mobile_app/core/network/api_exception.dart';

Future<AppDependencies> newCustomer() async {
  final d = RepositoryFactory.create(mode: DataSourceMode.mock);
  await d.authRepository.register(
    phoneNumber: '0912345678',
    password: 'Sample-Password-2026',
    fullName: 'Khách Thử',
    email: 'khach.thu@example.com',
  );
  return d;
}

void main() {
  test('each account owns one delivered sample order', () async {
    final d = await newCustomer();
    final repository = d.mvpOrdersRuntime!.repository;
    final sample = (await repository.firstPage()).items.single;
    expect(sample.status, 'DELIVERED');
    expect(sample.canPay, isFalse);
    final cases = await d.returnsRepository.cases();
    expect(cases.items.map((c) => c.orderId).toSet(), {sample.id});

    await d.authRepository.logout();
    await d.authRepository.login(
      phoneNumber: '0905123456',
      password: 'local-fixture',
    );
    expect((await repository.firstPage()).items.single.id, isNot(sample.id));
    await expectLater(
      d.returnsRepository.context(sample.id),
      throwsA(isA<ApiException>()),
    );
  });

  testWidgets('a new customer can request a return from the sample order', (
    tester,
  ) async {
    final d = (await tester.runAsync(newCustomer))!;
    await tester.pumpWidget(
      OmaApp(initialLocation: '/account', dependencies: d),
    );
    await tester.pumpAndSettle();

    Future<void> open(Finder target) async {
      await tester.scrollUntilVisible(
        target,
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.ensureVisible(target);
      await tester.pumpAndSettle();
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    await open(find.text('Đơn hàng của tôi'));
    await open(find.textContaining('LOCAL-MAU-0001'));
    await open(find.text('Tạo yêu cầu đổi trả'));
    expect(find.text('Mã tệp bằng chứng'), findsNothing);
    expect(find.text('Số tài khoản'), findsNothing);

    await tester.tap(find.byIcon(Icons.add).first);
    await tester.pumpAndSettle();
    await open(find.byType(DropdownButtonFormField<String>));
    await tester.tap(find.byType(DropdownMenuItem<String>).last);
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, 'Mô tả tình trạng'),
      'Hộp bị móp một góc khi nhận.',
    );
    await open(find.text('Gửi yêu cầu đổi trả'));
    final cases = await d.returnsRepository.cases();
    expect(cases.items, hasLength(3));
    expect(cases.items.first.status, 'REQUESTED');
  });
}
