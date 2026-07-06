import { api } from "../../lib/api";
export const dynamic = "force-dynamic";
export default async function Page() {
  const response = await api.runs();
  const items = response.items ?? [];
  return (
    <>
      <h1>Report sync runs</h1>
      <p>Immutable executions and raw-before-normalized results.</p>
      <div className="table">
        {items.length === 0 ? (
          <div className="empty">No report sync runs yet.</div>
        ) : (
          items.map((r) => (
            <div className="tr" key={r.id}>
              <b>{r.source_key}</b>
              <span>{r.status}</span>
              <span>{r.pages_processed} pages</span>
              <span>
                {r.rows_mapped}/{r.rows_received} mapped
              </span>
              <span>{r.rows_failed} failed</span>
            </div>
          ))
        )}
      </div>
    </>
  );
}
