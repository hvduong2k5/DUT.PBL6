import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:mobile_app/core/error/failures.dart';
import 'package:mobile_app/core/network/api_exception.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';

const _interrupted = 'Câu trả lời bị gián đoạn. Bạn thử lại giúp Gói Huế nhé.';

enum AiMessageStatus { waiting, streaming, completed, interrupted }

class AiChatMessage extends Equatable {
  const AiChatMessage({
    required this.role,
    this.text = '',
    this.status = AiMessageStatus.completed,
    this.cards = const [],
    this.citations = const [],
    this.error,
    this.suggestCatalog = false,
    this.needsLogin = false,
  });
  final AiChatRole role;
  final String text;
  final AiMessageStatus status;
  final List<AiProductCard> cards;
  final List<String> citations;
  final String? error;
  final bool suggestCatalog;
  final bool needsLogin;

  AiChatMessage copyWith({
    String? text,
    AiMessageStatus? status,
    List<AiProductCard>? cards,
    List<String>? citations,
    String? error,
    bool? suggestCatalog,
    bool? needsLogin,
  }) => AiChatMessage(
    role: role,
    text: text ?? this.text,
    status: status ?? this.status,
    cards: cards ?? this.cards,
    citations: citations ?? this.citations,
    error: error ?? this.error,
    suggestCatalog: suggestCatalog ?? this.suggestCatalog,
    needsLogin: needsLogin ?? this.needsLogin,
  );

  @override
  List<Object?> get props => [
    role,
    text,
    status,
    cards,
    citations,
    error,
    suggestCatalog,
    needsLogin,
  ];
}

class AiChatState extends Equatable {
  const AiChatState({
    this.loading = true,
    this.error,
    this.messages = const [],
    this.sending = false,
  });
  final bool loading;
  final String? error;
  final List<AiChatMessage> messages;
  final bool sending;
  @override
  List<Object?> get props => [loading, error, messages, sending];
}

class AiChatCubit extends Cubit<AiChatState> {
  AiChatCubit(this._repository) : super(const AiChatState());
  final AiChatRepository _repository;

  Future<void> open() => _start(_repository.open);

  Future<void> startOver() async {
    if (state.sending) return;
    await _start(() async {
      await _repository.startOver();
      return const [];
    });
  }

  Future<void> _start(Future<List<AiHistoryMessage>> Function() load) async {
    emit(const AiChatState());
    try {
      final history = await load();
      if (isClosed) return;
      emit(
        AiChatState(
          loading: false,
          messages: [
            for (final message in history)
              AiChatMessage(role: message.role, text: message.text),
          ],
        ),
      );
    } catch (error) {
      if (isClosed) return;
      emit(AiChatState(loading: false, error: _whyClosed(error)));
    }
  }

  /// Names the service's code, so a report can say what went wrong.
  static String _whyClosed(Object error) {
    const message = 'Chưa kết nối được với trợ lý.';
    if (error is! ApiException) return message;
    final Failure(:kind, :code, message: reason) = error.failure;
    return switch (kind) {
      FailureKind.network ||
      FailureKind.timeout ||
      FailureKind.rateLimited => reason,
      _ => code == null ? message : '$message\nMã lỗi: $code',
    };
  }

  Future<void> send(String text) async {
    final question = text.trim();
    if (question.isEmpty || !_ready) return;
    await _ask(question, [
      ...state.messages,
      AiChatMessage(role: AiChatRole.user, text: question),
    ]);
  }

  /// Asks the last question again in place of its interrupted answer.
  Future<void> retry() async {
    final messages = state.messages;
    if (!_ready ||
        messages.length < 2 ||
        messages.last.status != AiMessageStatus.interrupted) {
      return;
    }
    final kept = messages.sublist(0, messages.length - 1);
    await _ask(kept.last.text, kept);
  }

  bool get _ready => !state.loading && !state.sending && state.error == null;

  Future<void> _ask(String question, List<AiChatMessage> before) async {
    var answer = const AiChatMessage(
      role: AiChatRole.assistant,
      status: AiMessageStatus.waiting,
    );
    void show({bool sending = true}) {
      if (isClosed) return;
      emit(
        AiChatState(
          loading: false,
          messages: [...before, answer],
          sending: sending,
        ),
      );
    }

    show();
    try {
      await for (final event in _repository.send(question)) {
        if (isClosed) return;
        answer = switch (event) {
          AiChatToken(:final text) => answer.copyWith(
            text: answer.text + text,
            status: AiMessageStatus.streaming,
          ),
          AiChatCards(:final cards) => answer.copyWith(cards: cards),
          AiChatCitations(:final sources) => answer.copyWith(
            citations: sources,
          ),
          AiChatDone(:final suggestCatalog, :final needsLogin) =>
            answer.copyWith(
              status: AiMessageStatus.completed,
              suggestCatalog: suggestCatalog,
              needsLogin: needsLogin,
            ),
          AiChatFailed(:final message, :final suggestCatalog) =>
            answer.copyWith(
              status: AiMessageStatus.interrupted,
              error: message,
              suggestCatalog: suggestCatalog,
            ),
        };
        show();
      }
      // The service died mid-turn: never present that as a full answer.
      if (answer.status == AiMessageStatus.waiting ||
          answer.status == AiMessageStatus.streaming) {
        answer = answer.copyWith(
          status: AiMessageStatus.interrupted,
          error: _interrupted,
        );
      }
    } catch (error) {
      answer = answer.copyWith(
        status: AiMessageStatus.interrupted,
        error: _explain(error),
      );
    }
    show(sending: false);
  }

  static String _explain(Object error) {
    if (error is! ApiException) return _interrupted;
    return switch (error.failure.kind) {
      FailureKind.rateLimited =>
        'Bạn đang gửi tin hơi nhanh. Vui lòng thử lại sau ít phút.',
      FailureKind.network ||
      FailureKind.timeout ||
      FailureKind.unauthenticated => error.failure.message,
      _ => _interrupted,
    };
  }
}
