import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/orders/data/mock_orders_repository.dart';
import 'package:mobile_app/features/returns/data/mock_returns_repository.dart';
import 'package:mobile_app/features/returns/domain/returns_repository.dart';
import 'package:mobile_app/features/returns/presentation/returns_cubit.dart';

class _Returns extends Mock implements ReturnsRepository {}

ReturnDraft draft(String line, {int quantity = 1}) => ReturnDraft(
  orderId: 'OM-8874',
  quantities: {line: quantity},
  reason: 'QUALITY_ISSUE',
  details: 'Nội dung thử nghiệm local.',
  evidenceFileIds: const ['550e8400-e29b-41d4-a716-446655440000'],
  bank: 'LOCALBANK',
  account: '12345678',
  holder: 'KHACH LOCAL',
);
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(() => registerFallbackValue(draft('FALLBACK')));
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  test(
    'local return owns server-fixture lines, caps quantities and keeps case ownership',
    () async {
      String? owner = 'C1';
      final repository = MockReturnsRepository(
        MockOrdersRepository(),
        () => owner,
      );
      final ctx = await repository.context('OM-8874');
      final line = ctx.lines.single;
      expect(line.id, startsWith('LOCAL-LINE-'));
      await expectLater(
        repository.create(draft('FORGED'), idempotencyKey: 'bad'),
        throwsA(isA<ApiException>()),
      );
      final result = await repository.create(
        draft(line.id),
        idempotencyKey: 'same',
      );
      expect(
        await repository.create(draft(line.id), idempotencyKey: 'same'),
        result,
      );
      expect((await repository.context('OM-8874')).lines.single.maximum, 1);
      final opened = await repository.detail(result);
      expect(opened.refund!.amount, Money.vnd(0));
      expect(opened.refund!.confirmed, isFalse);
      owner = 'C2';
      await expectLater(
        repository.detail(result),
        throwsA(isA<ApiException>()),
      );
      owner = null;
      await expectLater(
        repository.detail(result),
        throwsA(isA<ApiException>()),
      );
    },
  );
  test(
    'blocked production form never submits even with client-supplied line ID',
    () async {
      final repository = _Returns();
      when(() => repository.context('OM-8874')).thenAnswer(
        (_) async => const ReturnFormContext(
          orderId: 'OM-8874',
          blockingMessage: 'Unavailable',
        ),
      );
      final cubit = ReturnsCubit(repository);
      await cubit.load('OM-8874');
      await cubit.submit(draft('FORGED'));
      verifyNever(
        () => repository.create(
          any(),
          idempotencyKey: any(named: 'idempotencyKey'),
        ),
      );
      expect(cubit.state.createdId, isNull);
      await cubit.close();
    },
  );
  test('return retry keeps key; editing financial request renews it', () async {
    final repository = _Returns(), keys = <String>[];
    when(() => repository.context('OM-8874')).thenAnswer(
      (_) async => ReturnFormContext(
        orderId: 'OM-8874',
        lines: [
          ReturnLine(
            id: 'L1',
            name: 'Mẫu',
            variant: 'Hộp',
            maximum: 2,
            price: Money.vnd(1),
          ),
        ],
      ),
    );
    when(
      () => repository.create(
        any(),
        idempotencyKey: any(named: 'idempotencyKey'),
      ),
    ).thenAnswer((invocation) async {
      keys.add(invocation.namedArguments[#idempotencyKey] as String);
      throw StateError('offline');
    });
    final cubit = ReturnsCubit(repository);
    await cubit.load('OM-8874');
    await cubit.submit(draft('L1'));
    await cubit.submit(draft('L1'));
    await cubit.submit(draft('L1', quantity: 2));
    expect(keys[0], keys[1]);
    expect(keys[2], isNot(keys[1]));
    expect(cubit.state.pending, isFalse);
    await cubit.close();
  });
}
