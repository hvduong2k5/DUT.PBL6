import { describe, expect, it } from "vitest";
import { parseAdminSession, toEmployeeSession } from "./types";
import type { IdentityProfile } from "@/lib/auth/identity";

const employee = { employeeId: "EMP-001", displayName: "Lê Thị Đoan Trang", email: "trang@oma.vn", jobTitle: "Sales Manager", department: "Kinh doanh B2B" };

describe("admin session projection", () => {
  it("exposes the packing menu only with a scoped fulfillment read grant", () => {
    const permissionCode = "FULFILLMENT_TASK_READ";
    const profile: IdentityProfile = {
      principalId: "77777777-7777-4777-8777-777777777777", principalType: "EMPLOYEE",
      provisioningStatus: "ACTIVE", email: "packing@example.test", displayName: "Packing",
      roles: [{ roleCode: "PACKING", scopeType: "WAREHOUSE", scopeId: "WH-1" }],
      permissions: [permissionCode],
      permissionGrants: [{ permissionCode, scopeType: "WAREHOUSE", scopeId: "WH-1" }],
    };
    expect(toEmployeeSession(profile)?.permissions).toContain(permissionCode);
    expect(toEmployeeSession({ ...profile, permissionGrants: [] })?.permissions).not.toContain(permissionCode);
    expect(toEmployeeSession({ ...profile, provisioningStatus: "SUSPENDED" })?.permissions).not.toContain(permissionCode);
  });

  it("projects explicit warehouse custody permissions without deriving them from Care or role names", () => {
    const profile: IdentityProfile = { principalId: "77777777-7777-4777-8777-777777777777", principalType: "EMPLOYEE", email: "warehouse@example.test", displayName: "Receiving employee", provisioningStatus: "ACTIVE", roles: [{ roleCode: "ADMIN", roleName: "Admin", scopeType: "GLOBAL" }], permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"] };
    expect(toEmployeeSession(profile)?.permissions).not.toContain("RETURN_GOODS_VIEW");
    expect(toEmployeeSession(profile)?.permissions).not.toContain("RETURN_GOODS_RECEIVE");
    expect(toEmployeeSession(profile)?.permissions).not.toContain("RETURN_GOODS_INSPECTION_VIEW");
    expect(toEmployeeSession({ ...profile, permissions: ["RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"] })?.permissions).toEqual(["RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"]);
    expect(toEmployeeSession({ ...profile, permissions: ["RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE"] })?.permissions).toEqual(["RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE"]);
  });
  it("keeps roles and effective permissions separate", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["SALES_MANAGER"], permissions: ["B2B_REQUEST_VIEW", "B2B_QUOTE_ISSUE", "PRODUCT_VIEW"], scopes: [{ resource: "B2B_REQUEST", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["SALES_MANAGER"], permissions: ["B2B_REQUEST_VIEW", "B2B_QUOTE_ISSUE", "PRODUCT_VIEW"] });
  });

  it("keeps catalogue permissions seeded after the web registry (152 live vs 139 registry)", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["SUPER_ADMIN"], permissions: ["FUTURE_CATALOGUE_VIEW"], scopes: [], version: 1 }))
      .toMatchObject({ permissions: ["FUTURE_CATALOGUE_VIEW"] });
    const profile: IdentityProfile = { principalId: "emp-super", principalType: "EMPLOYEE", email: "super@oma.vn", displayName: "Super", provisioningStatus: "ACTIVE", roles: [{ roleCode: "SUPER_ADMIN", scopeType: "GLOBAL" }], permissions: ["FUTURE_CATALOGUE_VIEW", "ROLE_VIEW"] };
    expect(toEmployeeSession(profile)?.permissions).toEqual(["FUTURE_CATALOGUE_VIEW", "ROLE_VIEW"]);
  });

  it("rejects malformed permissions", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["SALES_MANAGER"], permissions: ["ADMIN ALL; DROP"], scopes: [], version: 1 })).toBeUndefined();
  });

  it("accepts role codes supplied by Access Management without hardcoding them in the UI", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["PACKING"], permissions: ["PACKING_TASK_VIEW"], scopes: [{ resource: "PACKING_TASK", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ roles: ["PACKING"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["CUSTOM_OPERATIONS_ROLE"], permissions: ["ADMIN_DASHBOARD_VIEW"], scopes: [], version: 1 }))
      .toMatchObject({ roles: ["CUSTOM_OPERATIONS_ROLE"] });
  });

  it("accepts a system administrator with atomic administration permissions", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["SYSTEM_ADMIN"], permissions: ["EMPLOYEE_ACCOUNT_VIEW", "ACCESS_REVIEW_VIEW", "ROLE_ASSIGN"], scopes: [{ resource: "EMPLOYEE_ACCOUNT", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["SYSTEM_ADMIN"], permissions: ["EMPLOYEE_ACCOUNT_VIEW", "ACCESS_REVIEW_VIEW", "ROLE_ASSIGN"] });
  });

  it("projects ANALYTICS_SUPPLY_VIEW so the analytics gate can read it", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["ANALYST"], permissions: ["ANALYTICS_SUPPLY_VIEW"], scopes: [], version: 1 }))
      .toMatchObject({ permissions: ["ANALYTICS_SUPPLY_VIEW"] });
    const profile: IdentityProfile = {
      principalId: "emp-analyst", principalType: "EMPLOYEE", email: "analyst@oma.vn",
      displayName: "Analyst", provisioningStatus: "ACTIVE",
      roles: [{ roleCode: "ANALYST", scopeType: "GLOBAL" }],
      permissions: ["ANALYTICS_SUPPLY_VIEW"],
      permissionGrants: [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "GLOBAL", scopeId: null }]
    };
    expect(toEmployeeSession(profile)?.permissions).toContain("ANALYTICS_SUPPLY_VIEW");
  });

  it("uses one Warehouse role while permissions distinguish management from workbench", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["WAREHOUSE"], permissions: ["INVENTORY_VIEW", "INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"], scopes: [{ resource: "INVENTORY", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["WAREHOUSE"], permissions: ["INVENTORY_VIEW", "INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["WAREHOUSE"], permissions: ["INVENTORY_VIEW", "WAREHOUSE_WORKBENCH_VIEW", "INVENTORY_RECEIPT_CREATE", "INVENTORY_ISSUE_CREATE", "INVENTORY_ADJUSTMENT_CREATE"], scopes: [{ resource: "INVENTORY", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["WAREHOUSE"], permissions: ["INVENTORY_VIEW", "WAREHOUSE_WORKBENCH_VIEW", "INVENTORY_RECEIPT_CREATE", "INVENTORY_ISSUE_CREATE", "INVENTORY_ADJUSTMENT_CREATE"] });
  });

  it("uses one Packing role while permissions and scopes distinguish management from workbench", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["PACKING"], permissions: ["PACKING_TASK_VIEW", "PACKING_MANAGEMENT_VIEW"], scopes: [{ resource: "PACKING_TASK", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["PACKING"], permissions: ["PACKING_TASK_VIEW", "PACKING_MANAGEMENT_VIEW"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["PACKING"], permissions: ["PACKING_TASK_VIEW", "PACKING_WORKBENCH_VIEW", "PACKING_CHECKLIST_UPDATE", "PACKING_TASK_COMPLETE"], scopes: [{ resource: "PACKING_TASK", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ roles: ["PACKING"], permissions: ["PACKING_TASK_VIEW", "PACKING_WORKBENCH_VIEW", "PACKING_CHECKLIST_UPDATE", "PACKING_TASK_COMPLETE"] });
  });

  it("keeps Shipment view and sensitive-recipient permissions separate", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["SALES_MANAGER"], permissions: ["SHIPMENT_VIEW", "SHIPMENT_MANAGEMENT_VIEW"], scopes: [{ resource: "SHIPMENT", level: "ALL" }], version: 1 }))
      .toMatchObject({ permissions: ["SHIPMENT_VIEW", "SHIPMENT_MANAGEMENT_VIEW"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["WAREHOUSE"], permissions: ["SHIPMENT_VIEW", "SHIPMENT_SENSITIVE_VIEW"], scopes: [{ resource: "SHIPMENT", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ permissions: ["SHIPMENT_VIEW", "SHIPMENT_SENSITIVE_VIEW"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["DELIVERY"], permissions: ["SHIPMENT_VIEW", "DELIVERY_WORKBENCH_VIEW", "SHIPMENT_SENSITIVE_VIEW"], scopes: [{ resource: "SHIPMENT", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ roles: ["DELIVERY"], permissions: ["SHIPMENT_VIEW", "DELIVERY_WORKBENCH_VIEW", "SHIPMENT_SENSITIVE_VIEW"] });
  });

  it("accepts Accountant with separate Payment permissions", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["ACCOUNTANT"], permissions: ["PAYMENT_VIEW", "PAYMENT_RECONCILIATION_VIEW", "PAYMENT_SENSITIVE_VIEW"], scopes: [{ resource: "PAYMENT", level: "ALL" }], version: 1 }))
      .toMatchObject({ roles: ["ACCOUNTANT"], permissions: ["PAYMENT_VIEW", "PAYMENT_RECONCILIATION_VIEW", "PAYMENT_SENSITIVE_VIEW"] });
  });

  it("keeps Return Case, evidence and financial permissions separate", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["CUSTOMER_SERVICE"], permissions: ["RETURN_CASE_VIEW", "RETURN_EVIDENCE_VIEW"], scopes: [{ resource: "RETURN_CASE", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ permissions: ["RETURN_CASE_VIEW", "RETURN_EVIDENCE_VIEW"] });
    expect(parseAdminSession({ authenticated: true, employee, roles: ["ACCOUNTANT"], permissions: ["RETURN_CASE_VIEW", "RETURN_FINANCIAL_VIEW"], scopes: [{ resource: "RETURN_CASE", level: "ALL" }], version: 1 }))
      .toMatchObject({ permissions: ["RETURN_CASE_VIEW", "RETURN_FINANCIAL_VIEW"] });
  });

  it("accepts atomic Customer Service Ticket permissions", () => {
    expect(parseAdminSession({ authenticated: true, employee, roles: ["CUSTOMER_SERVICE"], permissions: ["TICKET_QUEUE_VIEW", "TICKET_CONVERSATION_VIEW", "TICKET_CONTEXT_VIEW", "TICKET_INTERNAL_NOTE_VIEW"], scopes: [{ resource: "SUPPORT_TICKET", level: "ASSIGNED_ONLY" }], version: 1 }))
      .toMatchObject({ permissions: ["TICKET_QUEUE_VIEW", "TICKET_CONVERSATION_VIEW", "TICKET_CONTEXT_VIEW", "TICKET_INTERNAL_NOTE_VIEW"] });
  });
});

describe("employee session IAM alias expansion (F-37B administration)", () => {
  const staffProfile = { principalId: "p1", principalType: "EMPLOYEE" as const, email: "staff@example.com", displayName: "Staff One", provisioningStatus: "ACTIVE", roles: [{ roleCode: "ADMIN", roleName: "Administrator", scopeType: "GLOBAL" as const }], permissions: ["USER_VIEW", "ROLE_VIEW"] };

  it("lets the IAM USER_VIEW grant satisfy the administration page gates", () => {
    const session = toEmployeeSession(staffProfile);
    expect(session?.permissions).toContain("EMPLOYEE_ACCOUNT_VIEW");
    expect(session?.permissions).toContain("ACCESS_REVIEW_VIEW");
    expect(session?.permissions).toContain("ROLE_VIEW");
    // The registry covers the whole identity catalogue, USER_VIEW included.
    expect(session?.permissions).toContain("USER_VIEW");
  });

  it("does not invent administration access without the grant", () => {
    const session = toEmployeeSession({ ...staffProfile, permissions: ["ORDER_VIEW"] });
    expect(session?.permissions).not.toContain("EMPLOYEE_ACCOUNT_VIEW");
    expect(session?.permissions).not.toContain("ACCESS_REVIEW_VIEW");
  });
});

describe("employee session projection from identity profiles", () => {
  const profileWith = (permissions: string[]): IdentityProfile => ({
    principalId: "emp-1",
    principalType: "EMPLOYEE",
    email: "staff@oma.vn",
    displayName: "Staff One",
    provisioningStatus: "ACTIVE",
    roles: [{ roleCode: "ADMIN", scopeType: "GLOBAL" }],
    permissions
  });

  it("expands catalog IAM grants into the catalog workspace draft permission names", () => {
    const session = toEmployeeSession(profileWith(["CATALOG_VIEW", "CATALOG_MANAGE", "ORDER_VIEW", "USER_VIEW"]));
    expect(session?.permissions).toEqual(expect.arrayContaining(["CATALOG_VIEW", "CATALOG_MANAGE", "PRODUCT_VIEW", "PRODUCT_MANAGE", "ORDER_VIEW"]));
    // USER_VIEW is outside the web session vocabulary and stays out.
    // The registry covers the whole identity catalogue, USER_VIEW included.
    expect(session?.permissions).toContain("USER_VIEW");
  });

  it("does not invent draft permissions without the underlying IAM grant", () => {
    const session = toEmployeeSession(profileWith(["ORDER_VIEW"]));
    expect(session?.permissions).not.toContain("PRODUCT_VIEW");
    expect(session?.permissions).not.toContain("PRODUCT_MANAGE");
  });
  it("projects return action permissions without inventing a waiver from ADMIN", () => {
    const session = toEmployeeSession(profileWith(["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW", "RETURN_CASE_DECIDE"]));
    expect(session?.permissions).toEqual(expect.arrayContaining(["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW", "RETURN_CASE_DECIDE"]));
    expect(session?.permissions).not.toContain("RETURN_CASE_REFUND_WITHOUT_RETURN");
  });

  it("preserves warehouse Traceability grants even with an unrelated global role", () => {
    const scopeId = "11111111-1111-4111-8111-111111111111";
    const permissionGrants = ["traceability.read_internal", "traceability.create"].map((permissionCode) => ({ permissionCode, scopeType: "WAREHOUSE", scopeId }));
    const session = toEmployeeSession({ ...profileWith(["traceability.read_internal", "traceability.create"]), permissionGrants });
    expect(session?.permissionGrants).toEqual(permissionGrants);
    expect(session?.scopes).toContainEqual({ resource: "TRACEABILITY", level: "ASSIGNED_ONLY" });
    expect(session?.scopes).not.toContainEqual({ resource: "TRACEABILITY", level: "ALL" });
    expect(parseAdminSession(session)?.permissionGrants).toEqual(permissionGrants);
  });
  it("does not grant Traceability access from roles or flat permissions without valid scope tuples", () => {
    expect(toEmployeeSession(profileWith(["traceability.create"]))?.permissions).not.toContain("traceability.create");
    expect(toEmployeeSession({ ...profileWith(["traceability.create"]), permissionGrants: [{ permissionCode: "traceability.create", scopeType: "STORE", scopeId: "a" }] })?.permissions).not.toContain("traceability.create");
  });
  it("projects company execution for navigation without inventing management access",()=>{
    const session=toEmployeeSession(profileWith(["SHIPMENT_EXECUTE"]));
    expect(session?.permissions).toEqual(expect.arrayContaining(["SHIPMENT_EXECUTE","DELIVERY_WORKBENCH_VIEW"]));
    expect(session?.permissions).not.toContain("SHIPMENT_MANAGEMENT_VIEW");
    expect(toEmployeeSession(profileWith(["SHIPMENT_VIEW"]))?.permissions).not.toContain("SHIPMENT_EXECUTE");
  });
  it("projects dispatch navigation independently of driver execution",()=>{
    const session=toEmployeeSession(profileWith(["SHIPMENT_ASSIGN"]));expect(session?.permissions).toEqual(expect.arrayContaining(["SHIPMENT_ASSIGN","SHIPMENT_MANAGEMENT_VIEW"]));expect(session?.permissions).not.toContain("SHIPMENT_EXECUTE");
  });
});

describe("audit read scope projection", () => {
  const warehouse = "11111111-1111-4111-8111-111111111111";
  // The role is deliberately GLOBAL in every case: the audit scope must come
  // from the AUDIT_VIEW grant, never from the role scope.
  const auditor = (permissionGrants: IdentityProfile["permissionGrants"]): IdentityProfile => ({
    principalId: "emp-auditor",
    principalType: "EMPLOYEE",
    email: "auditor@oma.vn",
    displayName: "Auditor",
    provisioningStatus: "ACTIVE",
    roles: [{ roleCode: "AUDITOR", scopeType: "GLOBAL" }],
    permissions: ["AUDIT_VIEW"],
    permissionGrants
  });

  it("treats AUDIT_VIEW#GLOBAL as global and AUDIT_VIEW#WAREHOUSE as assigned-only", () => {
    const global = toEmployeeSession(auditor([{ permissionCode: "AUDIT_VIEW", scopeType: "GLOBAL", scopeId: null }]));
    expect(global?.permissions).toContain("AUDIT_VIEW");
    expect(global?.scopes).toContainEqual({ resource: "AUDIT", level: "ALL" });

    const scoped = toEmployeeSession(auditor([{ permissionCode: "AUDIT_VIEW", scopeType: "WAREHOUSE", scopeId: warehouse }]));
    expect(scoped?.permissions).toContain("AUDIT_VIEW");
    expect(scoped?.scopes).toContainEqual({ resource: "AUDIT", level: "ASSIGNED_ONLY" });
    expect(scoped?.scopes).not.toContainEqual({ resource: "AUDIT", level: "ALL" });

    // A flat permission without a valid scope tuple is not enough.
    expect(toEmployeeSession(auditor([]))?.permissions).not.toContain("AUDIT_VIEW");
  });
});
