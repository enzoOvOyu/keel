import { api, unwrap } from "@keel/api-client/index";
// Saving operator address goals advances the existing confirmed Plan, not the AI workflow or a device execution.
export async function syncAddressPlan(workspaceRevision: number) {
  const plan = unwrap(await api.GET("/fabric/plan"));
  if (!plan.implementation) return;
  return unwrap(
    await api.PUT("/fabric/plan", {
      body: {
        expected_revision: plan.revision,
        workspace_revision: workspaceRevision,
        planes: plan.planes,
        devices: plan.devices,
        groups: plan.groups,
        port_intents: plan.port_intents,
        implementation: plan.implementation,
        change_note: "更新设备地址规划",
      },
    }),
  );
}
