import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
test("dashboard exposes no send or AppFolio write controls", async () => {
  const root = join(dirname(fileURLToPath(import.meta.url)), "..", "app");
  const files = ["page.tsx", "work-orders/[id]/page.tsx", "sync-runs/page.tsx"];
  const source = (
    await Promise.all(files.map((file) => readFile(join(root, file), "utf8")))
  )
    .join("\n")
    .toLowerCase();
  for (const forbidden of [
    "send message",
    "send reply",
    "write back",
    "approve ai",
  ]) {
    assert.equal(source.includes(forbidden), false, forbidden);
  }
});
