import { useTranslation } from "react-i18next";
import { LocateFixed } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Page = S["KickoffDrawingPage"];
type Power = S["KickoffDrawingPower"];
export type DrawingFocus = {
  box: S["KickoffDrawingBox"];
  paths?: S["KickoffDrawingPoint"][][];
};

export function DrawingEvidence({
  page,
  roomKey,
  onLocate,
}: {
  page: Page;
  roomKey?: string;
  onLocate?: (focus: DrawingFocus) => void;
}) {
  const { t } = useTranslation();
  const annotations = page.annotations || [];
  const title = annotations.find((a) => a.kind === "title");
  const number = annotations.find((a) => a.kind === "drawing_number");
  const revision = annotations.find((a) => a.kind === "revision");
  const references = annotations.filter((a) => a.kind === "drawing_reference");
  const powers = page.power || [];
  const groups = new Map<Power["kind"], Power[]>();
  const evidenceKeys = new Set<string>();
  for (const power of powers) {
    if (power.kind !== "rack_power_limit" && power.kind !== "rack_design_load")
      continue;
    if (power.room_key && roomKey && power.room_key !== roomKey) continue;
    const prior = groups.get(power.kind) || [];
    prior.push(power);
    groups.set(power.kind, prior);
    for (const key of power.evidence_keys || []) evidenceKeys.add(key);
  }
  const details = annotations.filter(
    (a) => evidenceKeys.has(a.key) && a.kind !== "capacity",
  );
  const limits = (groups.get("rack_power_limit") || []).filter(
    (v) =>
      v.room_key === roomKey &&
      ["specific_rack", "each_rack_in_room"].includes(v.scope || "") &&
      ["W", "kW", "MW"].includes(v.unit),
  );
  return (
    <section
      className="border-b bg-card px-4 py-3"
      aria-label={t("roomDrawing.capacity")}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 className="text-sm font-medium">{t("roomDrawing.capacity")}</h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {limits.length
              ? t("roomDrawing.powerLimitCount", { count: limits.length })
              : t("roomDrawing.noPowerLimit")}
          </p>
        </div>
        {(number || title) && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="min-w-0"
            title={title?.text}
            disabled={!onLocate}
            onClick={() => {
              const mark = number || title;
              if (mark) onLocate?.(mark);
            }}
          >
            <LocateFixed />
            <span className="truncate">
              {number?.text || t("roomDrawing.titleBlock")}
              {revision
                ? " · " + t("roomDrawing.revision", { revision: revision.text })
                : ""}
            </span>
          </Button>
        )}
      </div>
      {groups.size > 0 && (
        <div className="mt-3 grid gap-2 sm:grid-cols-2">
          {Array.from(groups, ([kind, rows]) => (
            <details
              key={kind}
              open={kind === "rack_power_limit"}
              className="min-w-0 rounded-lg border text-xs"
            >
              <summary className="cursor-pointer px-3 py-2 text-foreground">
                {t("roomDrawing." + kind)}
                <span className="ml-2 tabular-nums text-muted-foreground">
                  {rows.length}
                </span>
              </summary>
              <ul className="max-h-44 divide-y overflow-auto border-t">
                {rows.map((power) => (
                  <li
                    key={power.key}
                    className="flex items-center justify-between gap-1 px-3 py-1.5"
                  >
                    <span className="min-w-0 break-words">
                      <span className="mr-2 font-medium tabular-nums">
                        {power.value} {power.unit}
                      </span>
                      <span className="mr-2 text-muted-foreground">
                        {power.scope === "each_rack_in_room"
                          ? t("roomDrawing.perRack")
                          : power.rack_key ||
                            t("roomDrawing.unverifiedPowerScope")}
                      </span>
                      <span className="text-muted-foreground">
                        {power.source_text}
                      </span>
                    </span>
                    {onLocate && (
                      <Button
                        type="button"
                        size="icon-sm"
                        variant="ghost"
                        className="shrink-0"
                        aria-label={t("roomDrawing.locateEvidence", {
                          text: power.source_text,
                        })}
                        onClick={() =>
                          onLocate({
                            box: power.box,
                            paths: page.associations
                              ?.filter(
                                (a) => a.from_key === power.key && a.path,
                              )
                              .map((a) => a.path!),
                          })
                        }
                      >
                        <LocateFixed />
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            </details>
          ))}
        </div>
      )}
      {references.length > 0 && (
        <details className="mt-2 text-xs text-muted-foreground">
          <summary className="cursor-pointer py-1">
            {t("roomDrawing.relatedDrawings")} · {references.length}
          </summary>
          <div className="mt-1 flex flex-wrap gap-1">
            {references.map((ref) => (
              <Button
                key={ref.key}
                type="button"
                variant="ghost"
                size="sm"
                className="h-auto whitespace-normal px-2 py-1 text-left text-xs"
                disabled={!onLocate}
                onClick={() => onLocate?.(ref)}
              >
                {ref.text}
              </Button>
            ))}
          </div>
        </details>
      )}
      {details.length > 0 && (
        <details className="mt-2 text-xs text-muted-foreground">
          <summary className="cursor-pointer py-1">
            {t("roomDrawing.evidenceLinks")} · {details.length}
          </summary>
          <ul className="max-h-40 divide-y overflow-auto rounded-md border bg-surface">
            {details.map((annotation) => (
              <li key={annotation.key}>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  className="h-auto w-full justify-start whitespace-normal px-2 py-1 text-left text-xs"
                  disabled={!onLocate}
                  onClick={() =>
                    onLocate?.({
                      box: annotation.box,
                      paths: page.associations
                        ?.filter(
                          (link) =>
                            link.from_key === annotation.key && link.path,
                        )
                        .map((link) => link.path!),
                    })
                  }
                >
                  <LocateFixed /> {annotation.text}
                </Button>
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}
