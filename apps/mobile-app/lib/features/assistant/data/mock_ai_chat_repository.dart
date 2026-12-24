import 'package:mobile_app/core/models/money.dart';
import 'package:mobile_app/features/assistant/domain/ai_chat_repository.dart';
import 'package:mobile_app/features/catalog/domain/catalog_repository.dart';

/// Scripted answers over the sample catalog; no model is involved.
class MockAiChatRepository implements AiChatRepository {
  MockAiChatRepository(this._catalog, this._customerId);
  final CatalogRepository _catalog;
  final String? Function() _customerId;
  final _history = <String?, List<AiHistoryMessage>>{};
  final _historyUse = <String?, bool>{};

  List<AiHistoryMessage> get _messages =>
      _history.putIfAbsent(_customerId(), () => []);

  @override
  Future<List<AiHistoryMessage>> open() async => [..._messages];

  @override
  Future<void> startOver() async => _messages.clear();

  @override
  Stream<AiChatEvent> send(String text) async* {
    final messages = _messages..add(AiHistoryMessage(AiChatRole.user, text));
    await Future<void>.delayed(const Duration(milliseconds: 400));
    final question = text.toLowerCase();
    final (answer, cards, sources) = question.contains('phí giao')
        ? (
            'Phí giao hàng phụ thuộc địa chỉ nhận. Bạn thêm món vào giỏ rồi mở "Xem báo giá" để biết phí chính xác trước khi đặt nhé.',
            const <AiProductCard>[],
            const ['Chính sách giao hàng'],
          )
        : await _suggest(question);
    messages.add(AiHistoryMessage(AiChatRole.assistant, answer));
    for (final word in answer.split(' ')) {
      yield AiChatToken('$word ');
      await Future<void>.delayed(const Duration(milliseconds: 15));
    }
    if (cards.isNotEmpty) yield AiChatCards(cards);
    if (sources.isNotEmpty) yield AiChatCitations(sources);
    yield AiChatDone(suggestCatalog: cards.isEmpty && sources.isEmpty);
  }

  Future<(String, List<AiProductCard>, List<String>)> _suggest(
    String question,
  ) async {
    final budget = RegExp(r'dưới\s+([\d.]+)').firstMatch(question)?.group(1);
    final limit = budget == null
        ? null
        : Money.vnd(int.parse(budget.replaceAll('.', '')));
    final topic = [
      'mè xửng',
      'trà',
      'sen',
    ].where(question.contains).firstOrNull;
    final cards = [
      for (final product in await _catalog.products())
        if ((limit == null || product.price.compareTo(limit) <= 0) &&
            (topic == null || product.name.toLowerCase().contains(topic)))
          AiProductCard(
            id: product.id,
            name: product.name,
            sku: product.variants.firstOrNull?.sku ?? '',
            description: product.summary,
            price: product.price,
            stock: product.variants.firstOrNull?.stock,
            imageUrl: product.imageUrl,
          ),
    ].take(3).toList();
    return (
      cards.isEmpty
          ? 'Mình chưa tìm thấy món nào khớp yêu cầu này. Bạn thử nới ngân sách hoặc xem danh mục nhé.'
          : 'Mình tìm được ${cards.length} món hợp với yêu cầu của bạn:',
      cards,
      const <String>[],
    );
  }

  @override
  Future<void> feedback(String productId, AiFeedback signal) async {}
  @override
  Future<bool> historyUse() async => _historyUse[_customerId()] ?? false;
  @override
  Future<bool> setHistoryUse(bool value) async =>
      _historyUse[_customerId()] = value;
}
