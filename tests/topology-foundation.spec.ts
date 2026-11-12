import { test, expect } from "@playwright/test";
import { scopedTopologyQuery } from "../apps/web/src/features/topology/query-scope";
import {
  safeTopologyReturnTo,
  topologySelection,
} from "../apps/web/src/features/topology/state-model";
import type { Source } from "../apps/web/src/features/topology/query";

test("view filters cannot replace authorized scope or pinned revision", () => {
  const scope: Source = {
    project_id: "project-a",
    scope_type: "project",
    cmdb_revision_id: "revision-a",
    stage: "planning",
  };
  const result = scopedTopologyQuery(scope, {
    project_id: "project-b",
    deployment_id: "deployment-b",
    cmdb_revision_id: "revision-b",
    stage: "installed",
    q: "switch",
    root_id: "rack-a",
  });
  expect(result).toMatchObject({
    project_id: "project-a",
    deployment_id: undefined,
    cmdb_revision_id: "revision-a",
    stage: "planning",
    q: "switch",
    root_id: "rack-a",
  });
});
test("selection survives URL roundtrip and return target stays in project", () => {
  const params = new URLSearchParams({
    selected: "asset-id",
    selected_kind: "asset",
    rack: "rack-id",
    port: "port-id",
    cable: "cable-id",
    revision: "revision-id",
  });
  expect(
    topologySelection(new URLSearchParams(params.toString())),
  ).toMatchObject({
    asset_id: "asset-id",
    rack_id: "rack-id",
    port_id: "port-id",
    cable_id: "cable-id",
  });
  expect(safeTopologyReturnTo("/projects/a/topology?view=cabling", "a")).toBe(
    "/projects/a/topology?view=cabling",
  );
  for (const target of [
    "https://example.com",
    "//example.com",
    "/projects/b/topology",
    "/projects/a/../b/topology",
    "/projects/a/%2e%2e/b/topology",
  ])
    expect(safeTopologyReturnTo(target, "a")).toBeNull();
});
