import { ticketStatusLabels, TICKET_STATUSES, type SupportTicketDetail, type SupportTicketList, type SupportTicketSummary, type TicketPriority, type TicketSlaState, type TicketStatus } from "../types";

const categories: Record<string, string> = {
  ORDER: "Đơn hàng", PAYMENT: "Thanh toán", SHIPPING: "Giao hàng", PRODUCT_QUALITY: "Chất lượng sản phẩm",
  RETURN_REFUND: "Đổi trả và hoàn tiền", ACCOUNT: "Tài khoản", OTHER: "Khác",
};
type Row = Record<string, unknown>;
function row(value: unknown): Row { if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Invalid Care object"); return value as Row; }
function text(value: unknown): string { return typeof value === "string" ? value : ""; }
function rows(value: unknown): Row[] { if (!Array.isArray(value)) throw new Error("Invalid Care collection"); return value.map(row); }
function timestamp(value: unknown): string { const result = text(value); if (!result || Number.isNaN(Date.parse(result))) throw new Error("Invalid Care timestamp"); return result; }
function sla(due: unknown, completed: unknown, paused: boolean) {
  const dueAt = timestamp(due);
  const state: TicketSlaState = completed ? "COMPLETE" : paused ? "PAUSED" : Date.parse(dueAt) < Date.now() ? "OVERDUE" : Date.parse(dueAt) - Date.now() < 3600000 ? "AT_RISK" : "ON_TRACK";
  return { state, stateLabel: { COMPLETE: "Hoàn tất", PAUSED: "Tạm dừng", OVERDUE: "Quá hạn", AT_RISK: "Gần hạn", ON_TRACK: "Đúng hạn" }[state], dueAt };
}
export function mapCareSummary(item: Row): SupportTicketSummary {
  const status = text(item.status) as TicketStatus;
  const priority = text(item.priority) as TicketPriority;
  if (!text(item.id) || !TICKET_STATUSES.includes(status) || !["LOW", "NORMAL", "HIGH", "URGENT"].includes(priority) || !Number.isInteger(item.version)) throw new Error("Invalid Care ticket");
  return {
    ticketId: text(item.id), ticketNumber: text(item.code), subjectCode: text(item.category), subjectLabel: categories[text(item.category)] ?? text(item.category), title: text(item.subject),
    customerLabel: text(item.customer_id), customerMode: "REGISTERED", channelCode: "IN_APP", channelLabel: "Trong ứng dụng",
    status, statusLabel: ticketStatusLabels[status], priority, priorityLabel: { LOW: "Thấp", NORMAL: "Bình thường", HIGH: "Cao", URGENT: "Khẩn cấp", IMPORTANT: "Quan trọng" }[priority], queueLabel: text(item.assigned_queue) || "Chưa có hàng đợi", assigneeLabel: text(item.assigned_staff_id) || null,
    firstResponseSla: sla(item.first_response_due_at, item.first_responded_at, false), resolutionSla: sla(item.resolution_due_at, item.resolved_at, status === "WAITING_CUSTOMER"),
    linkedReferenceCount: item.order_id ? 1 : 0, unreadCount: 0, lastMessageAt: timestamp(item.updated_at), updatedAt: timestamp(item.updated_at), revision: item.version as number,
  };
}
export function mapCareList(payload: unknown): SupportTicketList {
  const envelope = row(payload); const items = rows(envelope.data).map(mapCareSummary); const meta = row(envelope.meta);
  return { items, nextCursor: text(meta.next_cursor) || null,
    statusCounts: [{ status: "ALL", label: "Trang hiện tại", count: items.length }, ...TICKET_STATUSES.map(status => ({ status, label: ticketStatusLabels[status], count: items.filter(item => item.status === status).length }))],
    subjects: [], channels: [{ code: "IN_APP", label: "Trong ứng dụng" }], calculatedAt: new Date().toISOString() };
}
function statusLabel(value: unknown) {
  const code = text(value);
  return TICKET_STATUSES.includes(code as TicketStatus) ? ticketStatusLabels[code as TicketStatus] : code;
}
export function mapCareDetail(payload: unknown, permissions: readonly string[]): SupportTicketDetail {
  const item = row(row(payload).data); const summary = mapCareSummary(item);
  const conversation = permissions.includes("TICKET_CONVERSATION_VIEW"); const notes = permissions.includes("TICKET_INTERNAL_NOTE_VIEW"); const context = permissions.includes("TICKET_CONTEXT_VIEW");
  const messages: SupportTicketDetail["messages"] = conversation ? rows(item.messages).map(message => ({ messageId: text(message.id), fileIds: Array.isArray(message.file_ids) ? message.file_ids.filter((id): id is string => typeof id === "string") : [], kind: "PUBLIC", senderRole: text(message.sender_type), senderLabel: message.sender_type === "CUSTOMER" ? "Khách hàng" : message.sender_type === "STAFF" ? "Nhân viên" : "Hệ thống", channelLabel: "Trong ứng dụng", deliveryStateLabel: message.delivery_status === "STORED" ? "Đã lưu" : text(message.delivery_status), content: text(message.content), sentAt: timestamp(message.created_at) })) : [];
  if (notes) messages.push(...rows(item.internal_notes).map(note => ({ messageId: text(note.id), kind: "INTERNAL_NOTE" as const, senderRole: "EMPLOYEE", senderLabel: text(note.author_id), channelLabel: "Nội bộ", deliveryStateLabel: "Đã lưu", content: text(note.content), sentAt: timestamp(note.created_at) })));
  messages.sort((a, b) => Date.parse(a.sentAt) - Date.parse(b.sentAt));
  return { ...summary, createdAt: timestamp(item.created_at), customer: { displayName: summary.customerLabel, contactDisplay: "Không cung cấp", profileLabel: "Khách đã đăng ký", masked: true }, messages, conversationMasked: !conversation && !notes,
    contextMasked: !context, context: context && item.order_id ? { order: { reference: text(item.order_id), statusLabel: "Chưa kết nối trạng thái Order" }, payment: null, shipment: null, returnCase: null, sourcesUpdatedAt: summary.updatedAt } : null,
    history: rows(item.status_history).map(change => ({ eventId: text(change.id), label: [statusLabel(change.from_status), statusLabel(change.to_status)].filter(Boolean).join(" → "), actorLabel: text(change.actor_id), occurredAt: timestamp(change.created_at), detail: text(change.reason) || null })) };
}
