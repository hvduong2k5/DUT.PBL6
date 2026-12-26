class SupportOption {
  const SupportOption(
    this.code,
    this.label,
    this.description, {
    this.promise = '',
  });
  final String code, label, description, promise;
}

class SupportLinkedOrder {
  const SupportLinkedOrder(this.id, this.number, this.status, this.summary);
  final String id, number, status, summary;
}

class SupportContext {
  const SupportContext({
    required this.guest,
    required this.customerName,
    required this.customerContact,
    required this.subjects,
    required this.priorities,
    required this.orders,
    required this.servicePromise,
  });
  final bool guest;
  final String customerName, customerContact, servicePromise;
  final List<SupportOption> subjects, priorities;
  final List<SupportLinkedOrder> orders;
}

class SupportMessage {
  const SupportMessage({
    required this.id,
    required this.role,
    required this.sender,
    required this.message,
    required this.time,
    this.attachments = const [],
  });
  final String id, role, sender, message;
  final DateTime time;
  final List<String> attachments;
}

class SupportTicket {
  const SupportTicket({
    required this.id,
    required this.number,
    required this.title,
    required this.subject,
    required this.status,
    required this.description,
    required this.priority,
    required this.promise,
    required this.assignee,
    required this.messages,
    required this.canReply,
    this.order,
  });
  final String id,
      number,
      title,
      subject,
      status,
      description,
      priority,
      promise,
      assignee;
  final List<SupportMessage> messages;
  final bool canReply;
  final SupportLinkedOrder? order;
  SupportTicket withReply(SupportMessage value) => SupportTicket(
    id: id,
    number: number,
    title: title,
    subject: subject,
    status: status,
    description: description,
    priority: priority,
    promise: promise,
    assignee: assignee,
    canReply: canReply,
    order: order,
    messages: [...messages.where((m) => m.id != value.id), value],
  );
}

class SupportTicketSummary {
  const SupportTicketSummary({
    required this.id,
    required this.number,
    required this.title,
    required this.subject,
    required this.status,
    required this.updatedAt,
  });
  final String id, number, title, subject, status;
  final DateTime updatedAt;
}

class SupportTicketPageData {
  const SupportTicketPageData({required this.items, this.nextCursor});
  final List<SupportTicketSummary> items;
  final String? nextCursor;
}

abstract interface class SupportRepository {
  /// Real tickets belong to a signed-in customer; local mode also serves guests.
  bool get requiresLogin;
  Future<SupportContext> context();
  Future<SupportTicketPageData> tickets({String? cursor});
  Future<String> create({
    required String subject,
    required String title,
    required String message,
    required String priority,
    required String orderId,
    required String idempotencyKey,
  });
  Future<SupportTicket> ticket(String id);
  Future<SupportMessage> reply(
    String id,
    String message, {
    required String idempotencyKey,
  });
}
