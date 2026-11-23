import { useId } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Box = S["KickoffDrawingBox"];
type Zone = {
  key: string;
  box: Box;
  kind?: S["KickoffDrawingClearance"]["kind"];
  widthM?: number;
};
type Feature = Pick<S["KickoffDrawingSpatialFeature"], "key" | "box" | "kind">;

export type DrawingSpace = {
  axis: "x" | "y";
  metersPerPoint?: number;
  clearances: Zone[];
  features: Feature[];
};

export function DrawingSpaceLayer({
  data,
  factor,
  ox,
  oy,
  zoom,
  active,
  select,
}: {
  data: DrawingSpace;
  factor: number;
  ox: number;
  oy: number;
  zoom: number;
  active?: string;
  select?: (key: string) => void;
}) {
  const { t } = useTranslation();
  const pattern = useId();
  const hatch = 7 / zoom;
  const located = (box: Box) => ({
    x: ox + box.x * factor,
    y: oy + box.y * factor,
    width: box.width * factor,
    height: box.height * factor,
  });
  const interactive = (key: string, label: string) => ({
    role: select ? "button" : undefined,
    tabIndex: select ? 0 : undefined,
    "aria-label": label,
    "aria-pressed": select ? active === key : undefined,
    className: select
      ? "group nopan nodrag pointer-events-auto cursor-pointer outline-none"
      : undefined,
    onClick: select ? () => select(key) : undefined,
    onKeyDown: select
      ? (event: React.KeyboardEvent<SVGGElement>) => {
          if (event.key === "Enter" || event.key === " ") {
            event.preventDefault();
            select(key);
          }
        }
      : undefined,
  });
  return (
    <>
      {data.features.length > 0 && (
        <defs>
          <pattern
            id={pattern}
            width={hatch}
            height={hatch}
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(35)"
          >
            <path
              d={`M0 0v${hatch}`}
              strokeWidth={1 / zoom}
              className="stroke-warning/55"
            />
          </pattern>
        </defs>
      )}
      {data.clearances.map(({ key, box, kind, widthM }) => {
        const r = located(box);
        const name = t("roomDrawing.aisle." + (kind || "untyped"));
        const size = widthM == null ? "" : `${widthM.toFixed(2)} m`;
        const available = Math.min(r.width, r.height) * zoom;
        return (
          <g
            key={key}
            {...interactive(key, [name, size].filter(Boolean).join(" · "))}
          >
            <title>{[name, size].filter(Boolean).join(" · ")}</title>
            <rect
              {...r}
              className={
                (kind === "cold"
                  ? "fill-info/15 stroke-info/35"
                  : kind === "hot"
                    ? "fill-warning/15 stroke-warning/45"
                    : "fill-muted/45 stroke-border") +
                (active === key ? " stroke-primary stroke-2" : "") +
                " group-focus-visible:stroke-ring group-focus-visible:stroke-2"
              }
              vectorEffect="non-scaling-stroke"
            />
            {size && available >= 47 && (
              <text
                x={r.x + r.width / 2}
                y={r.y + r.height / 2}
                textAnchor="middle"
                dominantBaseline="central"
                className="pointer-events-none fill-muted-foreground tabular-nums"
                style={{ fontSize: 10 / zoom }}
              >
                {size}
              </text>
            )}
          </g>
        );
      })}
      {data.features.map(({ key, box, kind }) => {
        const r = located(box);
        const label = t("roomDrawing.feature." + kind);
        return (
          <g key={key} {...interactive(key, label)}>
            <title>{label}</title>
            <rect {...r} fill={`url(#${pattern})`} />
            <rect
              {...r}
              fill="transparent"
              className={
                active === key
                  ? "stroke-primary stroke-2"
                  : "stroke-warning group-focus-visible:stroke-ring group-focus-visible:stroke-2"
              }
              strokeDasharray={kind === "aisle_containment" ? "4 3" : undefined}
              vectorEffect="non-scaling-stroke"
            />
          </g>
        );
      })}
    </>
  );
}
