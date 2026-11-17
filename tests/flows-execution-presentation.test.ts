import { test } from "node:test";
import assert from "node:assert/strict";
import {
  executionDuration,
  uniqueTargetResult,
  isLocalTrial,
  localDateInput,
} from "../apps/web/src/features/flows/executionPresentation.ts";
test("device results require unique exact stable IDs", () => {
  const rows = [
    { target_id: "ci-1", status: "failed" },
    { target_id: "ci-2", status: "success" },
  ];
  assert.equal(uniqueTargetResult("ci-1", rows)?.status, "failed");
  assert.equal(uniqueTargetResult("CI-1", rows), undefined);
  assert.equal(uniqueTargetResult("ci-1", [...rows, rows[0]]), undefined);
});
test("unknown or inconsistent times never become zero duration", () => {
  assert.equal(executionDuration(null, "2026-11-17T00:00:00Z"), "—");
  assert.equal(executionDuration("bad", "2026-11-17T00:00:00Z"), "—");
  assert.equal(
    executionDuration("2026-11-17T00:02:00Z", "2026-11-17T00:00:00Z"),
    "—",
  );
  assert.equal(
    executionDuration("2026-11-17T08:00:00+08:00", "2026-11-17T00:01:30Z"),
    "1m 30s",
  );
});
test("local trials remain identified after native replay without a new receipt", () => {
  assert.equal(
    isLocalTrial({ labels: [{ key: "keel_script_trial", value: "true" }] }),
    true,
  );
  assert.equal(isLocalTrial({ labels: [] }), false);
  assert.equal(localDateInput("bad"), "");
});
test("owning-module outputs must be validated, versioned and uniquely identify the submitted asset", async () => {
  const { businessTargetResult } =
    await import("../apps/web/src/features/flows/executionPresentation.ts");
  const output = {
    schema_version: "fabric.collection.output.v1",
    targets: [{ asset_id: "ci-1", status: "failed", error: "actual failure" }],
  };
  assert.equal(businessTargetResult("ci-1", output, true)?.status, "failed");
  assert.equal(businessTargetResult("ci-1", output, false), undefined);
  assert.equal(businessTargetResult("other", output, true), undefined);
  assert.equal(
    businessTargetResult(
      "ci-1",
      { ...output, schema_version: "unknown" },
      true,
    ),
    undefined,
  );
});
