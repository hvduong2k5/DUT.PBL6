import { caseIdPattern } from "./model";
import { inspectionScope, parseInspectionReceipt, timestamp, type InspectionReceipt, type InspectionScope } from "./inspection-model";

const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
function fields(v: unknown, names: string[]): v is Record<string, unknown> {
  return object(v) && Object.keys(v).length === names.length && names.every(n => Object.hasOwn(v,n));
}
export interface CustodyScope extends InspectionScope { approved: Record<string, number> }
export interface CustodyProjection {
  contract_version: "inventory-return-custody.v1"; registration: InspectionReceipt;
  receipt: null | { receipt_id: string; warehouse_id: string; status: "RECEIVED_PENDING_INSPECTION"; revision: 1; received_at: string; lines: Array<{case_line_id: string; received_quantity: number}> };
}
export function custodyScope(value: unknown, id: string): CustodyScope {
  const scope = inspectionScope(value,id);
  if (!object(value) || !object(value.decision) || !Array.isArray(value.decision.lines) || !Array.isArray(value.lines)) throw new Error("Invalid approval");
  const requested = new Map<string,number>();
  for (const l of value.lines) {
    if (!object(l) || !uuid(l.case_line_id) || requested.has(l.case_line_id) || !Number.isInteger(l.requested_quantity) || Number(l.requested_quantity)<1) throw new Error("Invalid case lines");
    requested.set(l.case_line_id,Number(l.requested_quantity));
  }
  const approved: Record<string,number> = {}; const seen = new Set<string>();
  for (const l of value.decision.lines) {
    if (!object(l) || !uuid(l.return_case_line_id) || seen.has(l.return_case_line_id) || !requested.has(l.return_case_line_id) || !Number.isInteger(l.approved_quantity) || Number(l.approved_quantity)<0 || Number(l.approved_quantity)>2147483647 || Number(l.approved_quantity)>requested.get(l.return_case_line_id)!) throw new Error("Invalid approved quantities");
    seen.add(l.return_case_line_id); if (Number(l.approved_quantity)>0) approved[l.return_case_line_id]=Number(l.approved_quantity);
  }
  if (!Object.keys(approved).length || Object.keys(approved).length>50) throw new Error("Invalid physical scope");
  return {...scope,approved};
}
export function parseCustody(value: unknown, id: string, scope?: CustodyScope): CustodyProjection {
  const bad = () => new Error("Phản hồi nhận hàng không đúng phạm vi; chưa thể xác nhận kết quả.");
  if (!fields(value,["data"]) || !fields(value.data,["contract_version","registration","receipt"]) || value.data.contract_version!=="inventory-return-custody.v1") throw bad();
  const d=value.data;
  const registration=parseInspectionReceipt({data:d.registration},id,scope?.decision,scope);
  if (d.receipt===null) return {contract_version:"inventory-return-custody.v1",registration,receipt:null};
  const r=d.receipt;
  if (!fields(r,["receipt_id","warehouse_id","status","revision","lines","received_at"]) || !uuid(r.receipt_id) || !uuid(r.warehouse_id) || r.status!=="RECEIVED_PENDING_INSPECTION" || r.revision!==1 || !timestamp(r.received_at) || Date.parse(r.received_at)<Date.parse(registration.created_at) || !Array.isArray(r.lines) || !r.lines.length || r.lines.length>50) throw bad();
  const seen=new Set<string>(); let positive=false;
  for (const l of r.lines) {
    if (!fields(l,["case_line_id","received_quantity"]) || !uuid(l.case_line_id) || seen.has(l.case_line_id) || !Number.isInteger(l.received_quantity) || Number(l.received_quantity)<0 || Number(l.received_quantity)>2147483647 || scope && (!Object.hasOwn(scope.approved,l.case_line_id) || Number(l.received_quantity)>scope.approved[l.case_line_id])) throw bad();
    seen.add(l.case_line_id); positive ||= Number(l.received_quantity)>0;
  }
  if (!positive || scope && seen.size!==Object.keys(scope.approved).length) throw bad();
  return {contract_version:"inventory-return-custody.v1",registration,receipt:r as unknown as NonNullable<CustodyProjection["receipt"]>};
}
