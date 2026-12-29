import { caseIdPattern } from "./model";
import { timestamp } from "./inspection-model";

export interface DisposalProjection {
  case_id: string;
  completions: Array<{proposal_id: string; inspection_id: string; revision: number; occurred_at: string; observed_at: string;
    lines: Array<{case_line_id: string; quantity: number}>}>;
}
function fields(value: unknown, keys: string[]): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === keys.length && keys.every(k => Object.hasOwn(value,k));
}
const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
const integer = (v: unknown, min: number): v is number => Number.isInteger(v) && Number(v) >= min && Number(v) <= 2147483647;
export function parseDisposal(value: unknown, id: string): DisposalProjection {
  const bad = () => new Error("Kết quả xử lý hàng không hợp lệ hoặc sai hồ sơ.");
  if (!uuid(id) || !fields(value,["data"]) || !fields(value.data,["case_id","completions"]) || value.data.case_id !== id
    || !Array.isArray(value.data.completions) || value.data.completions.length > 100) throw bad();
  const proposals = new Set<string>();
  for (const c of value.data.completions) {
    if (!fields(c,["proposal_id","inspection_id","revision","lines","occurred_at","observed_at"]) || !uuid(c.proposal_id) || proposals.has(c.proposal_id)
      || !uuid(c.inspection_id) || !integer(c.revision,1) || !timestamp(c.occurred_at) || !timestamp(c.observed_at)
      || !Array.isArray(c.lines) || !c.lines.length || c.lines.length > 50) throw bad();
    proposals.add(c.proposal_id);
    const seen = new Set<string>();
    for (const line of c.lines) {
      if (!fields(line,["case_line_id","quantity"]) || !uuid(line.case_line_id) || seen.has(line.case_line_id) || !integer(line.quantity,0)) throw bad();
      seen.add(line.case_line_id);
    }
  }
  return value.data as unknown as DisposalProjection;
}
