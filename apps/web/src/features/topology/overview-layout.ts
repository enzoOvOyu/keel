import { useCallback, useEffect, useState } from "react";
import type { S } from "./query";
export function useOverviewWidth() {
  const [element, setElement] = useState<HTMLDivElement | null>(null);
  const ref = useCallback(
    (node: HTMLDivElement | null) => setElement(node),
    [],
  );
  const [width, setWidth] = useState(1100);
  useEffect(() => {
    if (!element) return;
    const resize = new ResizeObserver((entries) =>
      setWidth(Math.max(700, entries[0].contentRect.width)),
    );
    resize.observe(element);
    return () => resize.disconnect();
  }, [element]);
  return { ref, width };
}
export function rackMapLayout(
  groups: readonly S["TopologyGroup"][],
  width: number,
) {
  const columns = Math.max(3, Math.min(10, Math.floor((width - 48) / 124))),
    cell = (width - 48) / columns;
  return {
    height: Math.max(230, 80 + Math.ceil(groups.length / columns) * 146),
    items: groups.map((group, i) => ({
      group,
      x: 24 + (i % columns) * cell + cell / 2,
      y: 66 + Math.floor(i / columns) * 146,
    })),
  };
}
