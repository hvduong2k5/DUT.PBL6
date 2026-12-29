import { expect, it } from "vitest";
import { displayReference } from "./display-reference";

it("preserves staff business references while compacting UUIDs in summaries", () => {
  expect(displayReference("OD123124341")).toBe("OD123124341");
  expect(displayReference("HUE-WH-01")).toBe("HUE-WH-01");
  expect(displayReference("01234567-89ab-4cde-8123-123456789abc")).toBe("01234567…9abc");
});
