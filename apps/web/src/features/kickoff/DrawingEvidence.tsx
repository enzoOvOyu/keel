import { useTranslation } from "react-i18next";
import { LocateFixed } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Page = S["KickoffDrawingPage"];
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
  roomKey: string;
  onLocate: (focus: DrawingFocus) => void;
}) {
  const { t } = useTranslation();
  const limits = page.power?.filter(
    (p) => p.kind === "rack_power_limit" && p.room_key === roomKey,
  );
  if (!limits?.length) return null;

  const annotations = page.annotations || [];
  const title = annotations.find((a) => a.kind === "title");
  const number = annotations.find((a) => a.kind === "drawing_number");
  const revision = annotations.find((a) => a.kind === "revision");
  const references = annotations.filter((a) => a.kind === "drawing_reference");
  const evidenceKeys = new Set(limits.flatMap((p) => p.evidence_keys || []));
  const details = annotations.filter(
    (a) => evidenceKeys.has(a.key) && a.kind !== "capacity",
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
            {t("roomDrawing.powerLimitCount", { count: limits.length })}
          </p>
        </div>
        {(number || title) && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="min-w-0"
            title={title?.text}
            onClick={() => {
              const mark = number || title;
              if (mark) onLocate(mark);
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
      <ul className="mt-3 max-h-44 divide-y overflow-auto rounded-lg border text-xs">
        {limits.map((power) => (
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
                  : power.rack_key}
              </span>
              <span className="text-muted-foreground">{power.source_text}</span>
            </span>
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
                    ?.filter((a) => a.from_key === power.key && a.path)
                    .map((a) => a.path!),
                })
              }
            >
              <LocateFixed />
            </Button>
          </li>
        ))}
      </ul>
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
                onClick={() => onLocate(ref)}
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
                  onClick={() =>
                    onLocate({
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
