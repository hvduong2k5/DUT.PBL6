import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/assistant/presentation/ai_chat_cubit.dart';

class _Repository implements AiChatRepository {
  List<AiHistoryMessage> history = [];
  Object? openError;
  final sent = <String>[];
  Stream<AiChatEvent> Function(String text) reply = (_) => const Stream.empty();
  int resets = 0;
  @override
  Future<List<AiHistoryMessage>> open() async =>
      openError == null ? history : throw openError!;
  @override
  Stream<AiChatEvent> send(String text) {
    sent.add(text);
    return reply(text);
  }

  @override
  Future<void> startOver() async => resets++;
  @override
  Future<void> feedback(String productId, AiFeedback signal) async {}
  @override
  Future<bool> historyUse() async => false;
  @override
  Future<bool> setHistoryUse(bool value) async => value;
}

void main() {
  late _Repository repository;
  late AiChatCubit cubit;
  setUp(() {
    repository = _Repository();
    cubit = AiChatCubit(repository);
  });
  tearDown(() => cubit.close());

  test('opens with the saved history', () async {
    repository.history = const [AiHistoryMessage(AiChatRole.user, 'Chào')];
    await cubit.open();
    expect(cubit.state.loading, isFalse);
    expect(cubit.state.messages.single.text, 'Chào');
    expect(cubit.state.messages.single.status, AiMessageStatus.completed);
  });

  test('a failed start can be retried', () async {
    repository.openError = StateError('offline');
    await cubit.open();
    expect(cubit.state.error, isNotNull);
    repository.openError = null;
    await cubit.open();
    expect(cubit.state.error, isNull);
  });

  test('tokens build one answer until done', () async {
    await cubit.open();
    repository.reply = (_) => Stream.fromIterable(const [
      AiChatToken('Mè '),
      AiChatToken('xửng'),
      AiChatCitations(['Nguồn']),
      AiChatDone(needsLogin: true),
    ]);
    await cubit.send('  Tìm quà ');
    expect(repository.sent, ['Tìm quà']);
    final [question, answer] = cubit.state.messages;
    expect(question.role, AiChatRole.user);
    expect(answer.text, 'Mè xửng');
    expect(answer.citations, ['Nguồn']);
    expect(answer.needsLogin, isTrue);
    expect(answer.status, AiMessageStatus.completed);
    expect(cubit.state.sending, isFalse);
  });

  test('a stream without an ending is shown as interrupted', () async {
    await cubit.open();
    repository.reply = (_) => Stream.value(const AiChatToken('Mè'));
    await cubit.send('x');
    expect(cubit.state.messages.last.status, AiMessageStatus.interrupted);
    expect(
      cubit.state.messages.last.error,
      'Câu trả lời bị gián đoạn. Bạn thử lại giúp Gói Huế nhé.',
    );
  });

  test('retry replaces the broken answer and keeps one question', () async {
    await cubit.open();
    repository.reply = (_) => Stream.error(StateError('lost'));
    await cubit.send('Trà sen');
    repository.reply = (_) =>
        Stream.fromIterable(const [AiChatToken('Có'), AiChatDone()]);
    await cubit.retry();
    expect(repository.sent, ['Trà sen', 'Trà sen']);
    expect(cubit.state.messages.map((m) => m.text), ['Trà sen', 'Có']);
    await cubit.retry();
    expect(repository.sent, hasLength(2));
  });

  test('sending too fast has its own explanation', () async {
    await cubit.open();
    repository.reply = (_) => Stream.error(
      const ApiException(Failure(kind: FailureKind.rateLimited, message: 'x')),
    );
    await cubit.send('x');
    expect(
      cubit.state.messages.last.error,
      'Bạn đang gửi tin hơi nhanh. Vui lòng thử lại sau ít phút.',
    );
  });

  test('only one question runs at a time and blanks are ignored', () async {
    await cubit.open();
    final answer = StreamController<AiChatEvent>();
    repository.reply = (_) => answer.stream;
    final first = cubit.send('một');
    await cubit.send('hai');
    await cubit.startOver();
    expect(repository.resets, 0);
    answer.add(const AiChatDone());
    await answer.close();
    await first;
    await cubit.send('   ');
    expect(repository.sent, ['một']);
  });

  test('starting over empties the screen', () async {
    repository.history = const [AiHistoryMessage(AiChatRole.user, 'Chào')];
    await cubit.open();
    await cubit.startOver();
    expect(repository.resets, 1);
    expect(cubit.state.messages, isEmpty);
    expect(cubit.state.error, isNull);
  });

  test('closing the page mid-answer is quiet', () async {
    await cubit.open();
    final answer = StreamController<AiChatEvent>();
    repository.reply = (_) => answer.stream;
    final sending = cubit.send('x');
    await Future<void>.delayed(Duration.zero);
    await cubit.close();
    answer.add(const AiChatToken('muộn'));
    await answer.close();
    await sending;
  });
}
