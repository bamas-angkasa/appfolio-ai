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
export type DirectoryItem = Record<string, string | number | null>;
export type Page<T> = { items: T[]; page: number; page_size: number; total: number; next_page?: number };
export type Communication = { id:string; external_id:string; channel:string; direction?:string; status?:string; sender?:string; recipients?:string[]; subject?:string; body?:string; occurred_at?:string; last_synced_at:string; party_id?:string; party_name?:string; party_type?:string; attachments?:Array<{id:string;filename:string;content_type?:string;byte_size?:number;download_status:string}> };
export type CommunicationRun = {id:string;status:string;parties_total:number;parties_succeeded:number;parties_failed:number;pages_fetched:number;records_received:number;records_upserted:number;records_failed:number;cookie_status:string;error_summary?:string;created_at:string;finished_at?:string};
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const token = process.env.API_SERVER_TOKEN;
  if (!token) throw new Error("API_SERVER_TOKEN is required");
  const r = await fetch(base + path, {
	...init,
    cache: "no-store",
	headers: { Authorization: `Bearer ${token}`, "Content-Type":"application/json", ...init?.headers },
  });
  if (!r.ok) throw new Error(`API ${r.status}`);
  return r.json();
}
const get=<T>(path:string)=>request<T>(path);
export const api = {
  workOrders: (query = "") =>
    get<{ items: WorkOrder[]; next_cursor?: string }>(
      `/api/v1/work-orders${query}`,
    ),
  workOrder: (id: string) => get<WorkOrder>(`/api/v1/work-orders/${id}`),
  runs: () => get<{ items: SyncRun[] }>("/api/v1/sync-runs"),
  directory: (kind:string,page=1,pageSize=50)=>get<Page<DirectoryItem>>(`/api/v1/${kind}?page=${page}&page_size=${pageSize}`),
  health: ()=>get<{report_sources:Array<Record<string,unknown>>;communication_runs:CommunicationRun[]}>("/api/v1/integration-health"),
  communications: (query="")=>get<Page<Communication>>(`/api/v1/communications${query}`),
  communication: (id:string)=>get<Communication>(`/api/v1/communications/${id}`),
  communicationRuns: ()=>get<{items:CommunicationRun[]}>("/api/v1/communication-runs"),
  startCommunicationRun: ()=>request<{id:string;status:string}>("/api/v1/communication-runs",{method:"POST",body:"{}"}),
};
