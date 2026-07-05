import { api } from "../../../lib/api";
export const dynamic = "force-dynamic";
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const w = await api.workOrder(id);
  return (
    <article>
      <p className="eyebrow">Work order {w.appfolio_id}</p>
      <h1>{w.description || "Issue summary unavailable"}</h1>
      <dl>
        {[
          ["Status", w.status],
          ["Priority", w.priority],
          ["Type", w.type],
          ["Property", w.property],
          ["Unit", w.unit],
          ["Tenant", w.tenant],
          ["Homeowner", w.homeowner],
          ["Owner", w.owner],
          ["Vendor", w.vendor],
          ["Assigned user", w.assigned_user],
          [
            "Cost context",
            w.cost_total == null ? undefined : `$${w.cost_total.toFixed(2)}`,
          ],
          ["Created", w.created_at],
          ["Completed", w.completed_at],
          ["Source report", w.source_report],
          ["Raw row reference", w.source_row_id],
          ["Last synced", w.last_synced_at],
        ].map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v || "Not provided by official source"}</dd>
          </div>
        ))}
      </dl>
      <aside>
        Context appears only after its report row provides a stable link. Owner
        and financial fields require the manager API token and are omitted from
        staff responses.
      </aside>
    </article>
  );
}
