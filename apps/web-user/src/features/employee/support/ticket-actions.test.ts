import { describe, expect, it } from "vitest";
import { availableActions } from "./ticket-actions";
import type { TicketStatus } from "./types";
import { EMPLOYEE_NAVIGATION } from "../shared/navigation";

function options(status: TicketStatus, assigneeLabel: string | null, can: (permission: string) => boolean = () => true) {
  return availableActions({ status, assigneeLabel }, "actor", can).map(([name]) => name);
}

describe("Care staff ticket actions", () => {
  it("gates the inbox by queue permission", () => {
    const inbox = EMPLOYEE_NAVIGATION.flatMap(group => group.items).find(item => item.href === "/admin/support/tickets");
    expect(inbox?.permission).toBe("TICKET_QUEUE_VIEW");
  });
  it("keeps claim and triage separate from staff replies", () => {
    expect(options("NEW", null)).toEqual(["claim", "internal-notes", "transitions"]);
    expect(options("TRIAGED", null)).toEqual(["claim", "internal-notes"]);
    expect(options("NEW", null, () => false)).toEqual([]);
  });
  it.each(["ASSIGNED", "IN_PROGRESS", "WAITING_INTERNAL", "WAITING_CUSTOMER"] as const)("checks the assignee in %s", status => {
    expect(options(status, "actor")).toEqual(status === "ASSIGNED" ? ["messages", "internal-notes", "transitions", "release"] : ["messages", "internal-notes", "transitions"]);
    expect(options(status, "other")).toEqual(["internal-notes"]);
    expect(options(status, "other", p => p === "TICKET_REPLY")).toEqual([]);
  });
  it("does not offer replies after resolution or writes after closure", () => {
    expect(options("RESOLVED", "actor")).toEqual(["internal-notes", "transitions"]);
    expect(options("CLOSED", "actor")).toEqual([]);
  });
});
