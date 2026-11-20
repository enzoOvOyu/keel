import { useCallback, useEffect, useEffectEvent } from "react";
import { useSearchParams, projectFromURL, useNavigate } from "@/routing";
import { topologySelection, safeTopologyReturnTo } from "./state-model";
import type { SetView } from "./shared";

export function useTopologyNavigation() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const set: SetView = useCallback(
    (values) => {
      // Merge against the live URL, including selections made in this render.
      const next = new URLSearchParams(window.location.search);
      const view = values.view;
      if (
        view &&
        ["global", "fabric", "cabling", "trace", "racks"].includes(view)
      ) {
        for (const key of [...next.keys()]) {
          if (key.endsWith("cursor")) next.delete(key);
        }
        for (const key of [
          "mode",
          "member",
          "member_root",
          "row",
          "col",
          "bundle",
          "candidate",
          "connection",
          "cable",
          "status",
          "start_port",
        ])
          next.delete(key);
      }
      for (const [key, value] of Object.entries(values)) {
        if (value === null) next.delete(key);
        else next.set(key, value);
      }
      if (
        view &&
        ["global", "fabric", "cabling", "trace", "racks"].includes(view)
      ) {
        next.delete("view");
        if (values.return_to !== null) {
          const back = new URL(
            values.return_to ?? window.location.href,
            window.location.origin,
          );
          back.searchParams.delete("return_to");
          next.set("return_to", back.pathname + back.search);
        }
        navigate(`/topology/${view}?${next.toString()}`);
      } else setParams(next);
    },
    [navigate, setParams],
  );
  const open = !!params.get("selected");
  const closeSelection = useEffectEvent(() => {
    set({ selected: null, selected_kind: null });
  });
  useEffect(() => {
    if (!open) return;
    // Restore focus when the selection closes, not when its URL tab changes.
    const trigger =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") closeSelection();
    };
    window.addEventListener("keydown", escape);
    return () => {
      window.removeEventListener("keydown", escape);
      if (trigger?.isConnected) trigger.focus({ preventScroll: true });
    };
  }, [open]);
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
