import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import type { Cable } from "./model";
import type { SetView } from "./shared";

export function EngineeringEvidence({
  rows,
  view,
  set,
}: {
  rows: Cable[];
  view: string;
  set: SetView;
}) {
  const { t } = useTranslation();
  const missing = rows.filter((c) => !c.b).length;
  return (
    <section
      className="mb-4 rounded-lg border bg-surface"
      aria-label={t("topo.engineeringEvidence")}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-xs">
        <span className="text-muted-foreground">
          {t("topo.scopeEvidence", {
            connections: new Set(rows.map((c) => c.connection_id)).size,
            cables: new Set(rows.map((c) => c.cable_id).filter(Boolean)).size,
            ports: new Set(rows.flatMap((c) => (c.b ? [c.a, c.b] : [c.a])))
              .size,
          })}
        </span>
        {!!missing && (
          <Button
            variant="ghost"
            size="sm"
            className="text-warning"
            onClick={() =>
              set({
                view: "cabling",
                mode: "inventory",
                status: "incomplete",
                row: null,
                col: null,
                selected: null,
              })
            }
          >
            {t("topo.showIncomplete", { count: missing })}
          </Button>
        )}
      </div>
      {(view === "fabric" || view === "trace") && (
        <details className="border-t px-4 py-3 text-xs">
          <summary className="cursor-pointer font-medium">
            {t("topo.engineeringEvidence")}{" "}
            <span className="ml-2 font-normal text-muted-foreground">
              {t("topo.telemetryMissing")}
            </span>
          </summary>
          <div className="mt-4 grid gap-4 md:grid-cols-3">
            {[
              ["qosEvidence", "qosMissing", "qosDetail"],
              ["redundancyEvidence", "redundancyMissing", "redundancyDetail"],
              ["hardwareEvidence", "hardwareMissing", "hardwareDetail"],
            ].map(([title, status, detail]) => (
              <div key={title}>
                <h3 className="mb-2 font-semibold">{t("topo." + title)}</h3>
                <Badge variant="outline" className="whitespace-normal">
                  {t("topo." + status)}
                </Badge>
                <p className="mt-2 leading-relaxed text-muted-foreground">
                  {t("topo." + detail)}
                </p>
              </div>
            ))}
          </div>
        </details>
      )}
    </section>
  );
}
