import test from "node:test";
import assert from "node:assert/strict";
import { buildWorkOrderQuery } from "./work-order-query.ts";
test("allow-lists work-order filters", () => {
  const result = new URLSearchParams(
    buildWorkOrderQuery({ query: "leak", status: "Open", secret: "discard" }),
  );
  assert.equal(result.get("query"), "leak");
  assert.equal(result.get("status"), "Open");
  assert.equal(result.has("secret"), false);
  assert.equal(result.get("limit"), "24");
});
test("preserves filters across cursor pages", () => {
  const result = new URLSearchParams(
    buildWorkOrderQuery(
      { property_id: "P-1", priority: "Urgent" },
      { cursor: "opaque", limit: 50 },
    ),
  );
  assert.deepEqual(Object.fromEntries(result), {
    property_id: "P-1",
    priority: "Urgent",
    cursor: "opaque",
    limit: "50",
  });
});
