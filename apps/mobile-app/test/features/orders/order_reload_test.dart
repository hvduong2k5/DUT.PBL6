import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:mobile_app/features/orders/domain/mvp_order_models.dart';
import 'package:mobile_app/features/orders/domain/orders_repository.dart';
import 'package:mobile_app/features/orders/presentation/mvp_order_cubit.dart';
import 'package:mobile_app/features/orders/presentation/mvp_order_page.dart';
import 'package:mobile_app/features/orders/presentation/order_actions_pages.dart';
import 'package:mobile_app/features/orders/presentation/order_detail_page.dart';

import '../../support/mvp_order_fixtures.dart';

class _Orders extends Mock implements OrdersRepository {}

class _OrderCubit extends Mock implements MvpOrderCubit {}

void main() {
  testWidgets('order pages can retry after a failed load', (tester) async {
    final orders = _Orders();
    Future<Never> offline(Invocation _) => Future.delayed(
      const Duration(milliseconds: 10),
      () => throw StateError(''),
    );
    when(() => orders.order(any())).thenAnswer(offline);
    when(() => orders.tracking(any())).thenAnswer(offline);
    for (final page in [
      const OrderDetailPage(orderId: 'OM-1'),
      const OrderTrackingPage(orderId: 'OM-1'),
    ]) {
      await tester.pumpWidget(
        RepositoryProvider<OrdersRepository>.value(
          value: orders,
          child: MaterialApp(home: page),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Thử lại'));
      // The fake clock would otherwise fail the load before the next frame.
      await tester.pump();
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    }
    verify(() => orders.order('OM-1')).called(2);
    verify(() => orders.tracking('OM-1')).called(2);
  });

  for (final (status, visible) in [('DELIVERED', true), ('SHIPPED', false)]) {
    testWidgets(
      '$status order ${visible ? 'offers' : 'hides'} the return form',
      (tester) async {
        final cubit = _OrderCubit();
        final state = MvpOrderState(
          order: MvpOrder.fromJson({
            ...orderJson(),
            'status': status,
            'allowed_actions': <String>[],
          }),
        );
        when(() => cubit.state).thenReturn(state);
        when(() => cubit.stream).thenAnswer((_) => const Stream.empty());
        when(cubit.close).thenAnswer((_) async {});
        await tester.pumpWidget(
          BlocProvider<MvpOrderCubit>.value(
            value: cubit,
            child: const MaterialApp(home: MvpOrderPage()),
          ),
        );
        await tester.pump();
        await tester.scrollUntilVisible(
          find.text('Danh sách đơn hàng'),
          200,
          scrollable: find.byType(Scrollable).first,
        );
        expect(
          find.text('Tạo yêu cầu đổi trả'),
          visible ? findsOneWidget : findsNothing,
        );
      },
    );
  }
}
