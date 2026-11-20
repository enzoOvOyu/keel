import type { Target } from "./ExecutionShared";

export function isSimulation(target: Target) {
  return [target.message, target.baseline?.message].some((message) =>
    message?.startsWith("[SIMULATED / 模拟]"),
  );
}
