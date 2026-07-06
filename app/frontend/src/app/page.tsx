import Link from "next/link";
import { api } from "../lib/api";
import {
  buildWorkOrderQuery,
  stringValue,
  type WorkOrderSearch,
} from "../lib/work-order-query";
export const dynamic = "force-dynamic";
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<WorkOrderSearch>;
}) {
  const incoming = await searchParams;
  const [response,properties,units,tenants] = await Promise.all([
    api.workOrders(`?${buildWorkOrderQuery(incoming)}`),
    api.directory("properties",1,100),api.directory("units",1,100),api.directory("tenants",1,100),
  ]);
  const items = response.items ?? [];
  const { next_cursor } = response;
  return (
    <>
      <div className="title">
        <div>
          <p className="eyebrow">Official Reports API</p>
          <h1>Maintenance work orders</h1>
          <p>
            Canonical, read-only data. Dashboard requests never call AppFolio.
          </p>
        </div>
        <span>{items.length} cases</span>
      </div>
      <form className="filters">
        <input
          name="query"
          defaultValue={stringValue(incoming.query)}
          placeholder="Search ID, issue, property"
        />
        <select
          name="property_id"
          defaultValue={stringValue(incoming.property_id)}
        ><option value="">All properties</option>{properties.items.map(x=><option key={String(x.appfolio_id)} value={String(x.appfolio_id)}>{String(x.name)}</option>)}</select>
        <select
          name="unit_id"
          defaultValue={stringValue(incoming.unit_id)}
        ><option value="">All units</option>{units.items.map(x=><option key={String(x.appfolio_id)} value={String(x.appfolio_id)}>{String(x.property)} · {String(x.label??x.appfolio_id)}</option>)}</select>
        <select
          name="tenant_id"
          defaultValue={stringValue(incoming.tenant_id)}
        ><option value="">All tenants</option>{tenants.items.map(x=><option key={String(x.appfolio_id)} value={String(x.appfolio_id)}>{String(x.display_name)}</option>)}</select>
        <input
          name="status"
          defaultValue={stringValue(incoming.status)}
          placeholder="Status"
        />
        <input
          name="priority"
          defaultValue={stringValue(incoming.priority)}
          placeholder="Priority"
        />
        <input
          name="source"
          defaultValue={stringValue(incoming.source)}
          placeholder="Source report"
        />
        <button type="submit">Apply filters</button>
        <Link href="/">Clear</Link>
      </form>
      <section className="grid">
        {items.length === 0 ? (
          <div className="empty">
            No normalized work orders match these filters.
          </div>
        ) : (
          items.map((w) => (
            <Link className="card" href={`/work-orders/${w.id}`} key={w.id}>
              <div className="row">
                <b>{w.appfolio_id}</b>
                <em>{w.priority || "Priority unavailable"}</em>
              </div>
              <h2>
                {w.description || "Issue summary unavailable in source report"}
              </h2>
              <p>
                {w.property} · {w.unit || "Unit unavailable"}
              </p>
              <div className="row">
                <span>{w.status}</span>
                <small>
                  Synced {new Date(w.last_synced_at).toLocaleString()}
                </small>
              </div>
            </Link>
          ))
        )}
      </section>
      {next_cursor && (
        <div className="pager">
          <Link
            href={`/?${buildWorkOrderQuery(incoming, { cursor: next_cursor })}`}
          >
            Next page →
          </Link>
        </div>
      )}
    </>
  );
}
