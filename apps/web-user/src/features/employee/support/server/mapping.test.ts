import { describe, expect, it } from "vitest";
import { mapCareDetail, mapCareList } from "./mapping";
const ticket = { id: "5ec62d4a-0108-4da8-a562-a38debe807c5", code: "TKT-1", customer_id: "customer", subject: "Broken parcel", category: "SHIPPING", priority: "HIGH", status: "WAITING_INTERNAL", version: 4, order_id: "order", first_response_due_at: "2030-01-01T00:00:00Z", resolution_due_at: "2030-01-02T00:00:00Z", created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", messages: [{ id: "message", content: "public", created_at: "2026-01-01T00:00:00Z" }], internal_notes: [{ id: "note", content: "secret", created_at: "2026-01-01T00:00:00Z" }], status_history: [] };
describe("native Care mapping", () => {
  it("maps real data/meta envelopes and preserves cursor without inventing totals", () => {
    const value = mapCareList({ data: [ticket], meta: { next_cursor: "opaque" } });
    expect(value.items[0]).toMatchObject({ ticketId: ticket.id, priority: "HIGH", revision: 4 });
    expect(value.nextCursor).toBe("opaque"); expect(value.items[0].resolutionSla.state).not.toBe("PAUSED");
  });
  it("does not expose private fields without granular read grants", () => {
    const value = mapCareDetail({ data: ticket }, ["TICKET_QUEUE_VIEW"]);
    expect(value.messages).toEqual([]); expect(value.context).toBeNull();
  });
  it("allows notes independently and does not leak the public conversation", () => {
    const value = mapCareDetail({ data: ticket }, ["TICKET_INTERNAL_NOTE_VIEW"]);
    expect(value.messages.map(item => item.content)).toEqual(["secret"]);
  });
  it("maps conversations and context only when authorized", () => {
    const value = mapCareDetail({ data: ticket }, ["TICKET_CONVERSATION_VIEW", "TICKET_CONTEXT_VIEW"]);
    expect(value.messages.map(item => item.content)).toEqual(["public"]); expect(value.context?.order?.reference).toBe("order");
  });
  it("fails closed for malformed upstream payloads", () => {
    expect(() => mapCareList({ items: [] })).toThrow();
    expect(() => mapCareDetail({ data: { ...ticket, version: undefined } }, [])).toThrow();
  });
});
