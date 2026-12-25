import { redirect } from "next/navigation";

// Legacy route: returns now live at the single /admin/care/returns entry.
// Preserve the query string so old links keep their context.
export default async function LegacyReturnsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(await searchParams)) {
    if (Array.isArray(value)) value.forEach((entry) => query.append(key, entry));
    else if (value !== undefined) query.set(key, value);
  }
  const suffix = query.toString();
  redirect(suffix ? `/admin/care/returns?${suffix}` : "/admin/care/returns");
}
