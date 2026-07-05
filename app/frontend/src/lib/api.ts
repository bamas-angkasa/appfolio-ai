const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
export type WorkOrder = {
  id: string;
  appfolio_id: string;
  status: string;
  property: string;
  unit?: string;
  priority?: string;
  type?: string;
  description?: string;
  assigned_user?: string;
  tenant?: string;
  homeowner?: string;
  owner?: string;
  vendor?: string;
  cost_total?: number;
  created_at?: string;
  completed_at?: string;
  last_synced_at: string;
  source_report: string;
  source_row_id: string;
};
export type SyncRun = {
  id: string;
  source_key: string;
  status: string;
  pages_processed: number;
  rows_received: number;
  rows_mapped: number;
  rows_failed: number;
  started_at?: string;
  finished_at?: string;
  error_summary?: string;
};
async function get<T>(path: string): Promise<T> {
  const token = process.env.API_SERVER_TOKEN;
  if (!token) throw new Error("API_SERVER_TOKEN is required");
  const r = await fetch(base + path, {
    cache: "no-store",
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!r.ok) throw new Error(`API ${r.status}`);
  return r.json();
}
export const api = {
  workOrders: (query = "") =>
    get<{ items: WorkOrder[]; next_cursor?: string }>(
      `/api/v1/work-orders${query}`,
    ),
  workOrder: (id: string) => get<WorkOrder>(`/api/v1/work-orders/${id}`),
  runs: () => get<{ items: SyncRun[] }>("/api/v1/sync-runs"),
};
