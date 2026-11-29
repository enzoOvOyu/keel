import type { S, Target } from "./ExecutionShared";

export function pendingDeliveryIdentity(
  baseline?: S["ProvisionBaselineRecord"],
) {
  return (
    baseline?.observations?.some(
      (item) =>
        (item.item_id === "identity/serial" ||
          item.item_id.startsWith("gpu/")) &&
        ["candidate", "conflict", "rejected"].includes(item.status),
    ) ?? false
  );
}

export function isSimulation(target: Target) {
  return [target.message, target.baseline?.message].some(
    (message) =>
      message?.startsWith("[SIMULATED / 模拟]") ||
      message?.startsWith("SIM DEMO "),
  );
}

export function alignmentState(target: Target) {
  if (isSimulation(target)) return "simulated";
  if (target.delivered_revision_id) return "delivered";
  if (target.state !== "installed") return "preinstall";
  if (
    !target.baseline &&
    (!target.installed_management_address || !target.installed_serial_number)
  )
    return "noAccess";
  if (
    target.baseline?.state === "passed" &&
    target.baseline.observation_batch_id
  )
    return "recordIssues";
  return target.baseline?.state ?? "uncollected";
}

export function canCollectAlignment(target: Target) {
  return (
    !!target.installed_management_address &&
    !!target.installed_serial_number &&
    ["uncollected", "failed", "mismatch", "recordIssues"].includes(
      alignmentState(target),
    )
  );
}
