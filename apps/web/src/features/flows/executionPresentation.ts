export function localDateInput(value?: string | null): string {
  if (!value) return "";
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function executionDuration(
  start?: string | null,
  end?: string | null,
): string {
  if (!start || !end) return "—";
  const ms = new Date(end).getTime() - new Date(start).getTime();
  if (!Number.isFinite(ms) || ms < 0) return "—";
  const seconds = Math.floor(ms / 1000);
  if (seconds < 60) return `${seconds}s`;
  return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
}
export function uniqueTargetResult<T extends { target_id: string }>(
  id: string,
  results: T[],
): T | undefined {
  const matches = results.filter((r) => r.target_id === id);
  return matches.length === 1 ? matches[0] : undefined;
}
export function isLocalTrial(execution: {
  dispatch?: { scope_kind: string };
  labels: { key: string; value: string }[];
}): boolean {
  return (
    execution.dispatch?.scope_kind === "local_container" ||
    execution.labels.some(
      (l) => l.key === "keel_script_trial" && l.value === "true",
    )
  );
}

// Only consume owning-module outputs that passed its registered schema.
export function businessTargetResult(
  id: string,
  outputs: Record<string, unknown> | null | undefined,
  valid: boolean | null | undefined,
) {
  if (!valid || !outputs || !Array.isArray(outputs.targets)) return undefined;
  if (
    outputs.schema_version !== "fabric.collection.output.v1" &&
    outputs.schema_version !== "fabric.configuration.output.v1"
  )
    return undefined;
  const matches = outputs.targets.filter(
    (target): target is Record<string, unknown> =>
      typeof target === "object" && target !== null && target.asset_id === id,
  );
  return matches.length === 1 ? matches[0] : undefined;
}
