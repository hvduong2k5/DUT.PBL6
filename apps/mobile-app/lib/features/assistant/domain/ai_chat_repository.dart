import 'package:equatable/equatable.dart';
import 'package:mobile_app/core/models/money.dart';

enum AiChatRole { user, assistant }

class AiHistoryMessage extends Equatable {
  const AiHistoryMessage(this.role, this.text);
  final AiChatRole role;
  final String text;
  @override
  List<Object?> get props => [role, text];
}

class AiProductCard extends Equatable {
  const AiProductCard({
    required this.id,
    required this.name,
    this.sku = '',
    this.description = '',
    this.price,
    this.stock,
    this.imageUrl = '',
  });
  final String id;
  final String name;
  final String sku;
  final String description;
  final Money? price;
  final int? stock;
  final String imageUrl;
  @override
  List<Object?> get props => [
    id,
    name,
    sku,
    description,
    price,
    stock,
    imageUrl,
  ];
}

sealed class AiChatEvent extends Equatable {
  const AiChatEvent();
}

class AiChatToken extends AiChatEvent {
  const AiChatToken(this.text);
  final String text;
  @override
  List<Object?> get props => [text];
}

class AiChatCards extends AiChatEvent {
  const AiChatCards(this.cards);
  final List<AiProductCard> cards;
  @override
  List<Object?> get props => [cards];
}

class AiChatCitations extends AiChatEvent {
  const AiChatCitations(this.sources);
  final List<String> sources;
  @override
  List<Object?> get props => [sources];
}

class AiChatDone extends AiChatEvent {
  const AiChatDone({this.suggestCatalog = false, this.needsLogin = false});
  final bool suggestCatalog;
  final bool needsLogin;
  @override
  List<Object?> get props => [suggestCatalog, needsLogin];
}

class AiChatFailed extends AiChatEvent {
  const AiChatFailed(this.message, {this.suggestCatalog = false});
  final String message;
  final bool suggestCatalog;
  @override
  List<Object?> get props => [message, suggestCatalog];
}

enum AiFeedback {
  helpful('helpful'),
  notHelpful('not_helpful'),
  clicked('clicked');

  const AiFeedback(this.code);
  final String code;
}

abstract interface class AiChatRepository {
  /// Resumes the current owner's conversation or starts one.
  Future<List<AiHistoryMessage>> open();
  Stream<AiChatEvent> send(String text);

  /// Forgets the conversation on this device and starts another.
  Future<void> startOver();
  Future<void> feedback(String productId, AiFeedback signal);

  /// Whether a signed-in customer lets the service keep chat history.
  Future<bool> historyUse();
  Future<bool> setHistoryUse(bool value);
}
