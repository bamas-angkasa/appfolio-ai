export type WorkOrderSearch = Record<string, string | string[] | undefined>;
export const workOrderFilterKeys = [
  "query",
  "property_id",
  "unit_id",
  "tenant_id",
  "status",
  "priority",
  "source",
] as const;
export function stringValue(value: string | string[] | undefined) {
  return typeof value === "string" ? value : "";
}
export function buildWorkOrderQuery(
  incoming: WorkOrderSearch,
  options: { cursor?: string; limit?: number } = {},
) {
  const params = new URLSearchParams();
  for (const key of workOrderFilterKeys) {
    const value = incoming[key];
    if (typeof value === "string" && value) params.set(key, value);
  }
  const cursor = options.cursor ?? stringValue(incoming.cursor);
  if (cursor) params.set("cursor", cursor);
  params.set("limit", String(options.limit ?? 24));
  return params.toString();
}
