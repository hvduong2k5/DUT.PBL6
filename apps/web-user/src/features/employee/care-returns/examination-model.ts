import { caseIdPattern } from "./model";
import { timestamp } from "./inspection-model";

export interface ExaminationScope {
  contract_version: "inventory-return-inspection-request.v1";
  case_id: string; decision_id: string; decision_version: number; order_id: string; reverse_shipment_id: string;
  lines: Array<{case_line_id: string; order_line_id: string; sku: string; approved_quantity: number}>;
}
export interface ExaminationProjection {
  contract_version: "care-return-examination-projection.v1"; approved_scope: ExaminationScope; scope_hash: string;
  observation: null | {inspection_id: string; request_id: string; goods_receipt_id: string; warehouse_id: string;
    status: "RECORDED_PENDING_DISPOSITION"; disposition: "QUARANTINE"; revision: 1; recorded_at: string;
    lines: Array<{case_line_id: string; intact_quantity: number; damaged_quantity: number; undetermined_quantity: number}>};
}
function fields(value: unknown, keys: string[]): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === keys.length && keys.every(k => Object.hasOwn(value,k));
}
const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
const integer = (v: unknown, min = 0): v is number => Number.isInteger(v) && Number(v) >= min && Number(v) <= 2147483647;
function text(v: unknown, required: boolean): v is string {
  return typeof v === "string" && !v.includes("\0") && new TextEncoder().encode(v).length <= 100
    && (!required || !!v && v.trim() === v) && Array.from(v).every(c => {const n = c.codePointAt(0)!; return n < 0xd800 || n > 0xdfff;});
}
export function parseExamination(value: unknown, id: string): ExaminationProjection {
  const bad = () => new Error("Kết quả kiểm nhận không hợp lệ hoặc sai hồ sơ.");
  if (!uuid(id) || !fields(value,["data"]) || !fields(value.data,["contract_version","approved_scope","scope_hash","observation"])) throw bad();
  const data = value.data, scope = data.approved_scope;
  if (data.contract_version !== "care-return-examination-projection.v1" || typeof data.scope_hash !== "string" || !/^[0-9a-f]{64}$/u.test(data.scope_hash)
    || !fields(scope,["contract_version","case_id","decision_id","decision_version","order_id","reverse_shipment_id","lines"])
    || scope.contract_version !== "inventory-return-inspection-request.v1" || scope.case_id !== id || !uuid(scope.decision_id) || !uuid(scope.order_id) || !uuid(scope.reverse_shipment_id)
    || !integer(scope.decision_version,1) || !Array.isArray(scope.lines) || !scope.lines.length || scope.lines.length > 50) throw bad();
  const approved = new Map<string,number>(), orders = new Set<string>();
  for (const line of scope.lines) {
    if (!fields(line,["case_line_id","order_line_id","sku","approved_quantity"]) || !uuid(line.case_line_id) || approved.has(line.case_line_id)
      || !text(line.order_line_id,true) || orders.has(line.order_line_id) || !text(line.sku,false) || !integer(line.approved_quantity,1)) throw bad();
    approved.set(line.case_line_id,line.approved_quantity); orders.add(line.order_line_id);
  }
  const observation = data.observation;
  if (observation !== null) {
    if (!fields(observation,["inspection_id","request_id","goods_receipt_id","warehouse_id","status","disposition","revision","recorded_at","lines"])
      || !uuid(observation.inspection_id) || !uuid(observation.request_id) || !uuid(observation.goods_receipt_id) || !uuid(observation.warehouse_id)
      || observation.status !== "RECORDED_PENDING_DISPOSITION" || observation.disposition !== "QUARANTINE" || observation.revision !== 1 || !timestamp(observation.recorded_at)
      || !Array.isArray(observation.lines) || observation.lines.length !== approved.size) throw bad();
    const seen = new Set<string>(); let positive = false;
    for (const line of observation.lines) {
      if (!fields(line,["case_line_id","intact_quantity","damaged_quantity","undetermined_quantity"]) || !uuid(line.case_line_id) || seen.has(line.case_line_id)
        || !approved.has(line.case_line_id) || !integer(line.intact_quantity) || !integer(line.damaged_quantity) || !integer(line.undetermined_quantity)) throw bad();
      const total = line.intact_quantity + line.damaged_quantity + line.undetermined_quantity;
      if (total > approved.get(line.case_line_id)!) throw bad();
      seen.add(line.case_line_id); positive ||= total > 0;
    }
    if (!positive) throw bad();
  }
  return data as unknown as ExaminationProjection;
}
