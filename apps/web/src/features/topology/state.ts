import { useCallback, useEffect, useRef } from "react";
import { useSearchParams, projectFromURL } from "@/routing";
import { topologySelection, safeTopologyReturnTo } from "./state-model";
import type { SetView } from "./shared";

export function useTopologyNavigation() {
  const [params, setParams] = useSearchParams();
  const trigger = useRef<HTMLElement | null>(null);
  const set: SetView = useCallback(
    (values) =>
      setParams(() => {
        // Canvas events may finish after a selection in the same render; merge against the current URL.
        const next = new URLSearchParams(window.location.search);
        for (const [key, value] of Object.entries(values)) {
          if (value === null) next.delete(key);
          else next.set(key, value);
        }
        return next;
      }),
    [setParams],
  );
  const open = !!params.get("selected");
  useEffect(() => {
    if (!open) return;
    trigger.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") set({ selected: null, selected_kind: null });
    };
    window.addEventListener("keydown", escape);
    return () => {
      window.removeEventListener("keydown", escape);
      if (trigger.current?.isConnected)
        trigger.current.focus({ preventScroll: true });
    };
  }, [open, set]);
  return {
    params,
    set,
    selection: topologySelection(params),
    returnTo: safeTopologyReturnTo(
      params.get("return_to"),
      projectFromURL() ?? "",
    ),
  };
}
