import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import {
  Cable as CableIcon,
  Network,
  ArrowRight,
  Octagon,
  GitBranch,
} from "lucide-react";
import type { Snapshot, Cable } from "./model";
import { endpoint, members } from "./model";
import {
  CableTable,
  Choice,
  Empty,
  Heading,
  Modes,
  type SetView,
} from "./shared";
export function Trace({
  s,
  rows,
  trace,
  mode,
  set,
  inspect,
}: {
  s: Snapshot;
  rows: Cable[];
  trace: string;
  mode: string;
  set: SetView;
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const cable = trace
    ? rows.find((c) => c.view_key === trace)
    : s.mode === "mock"
      ? rows[0]
      : undefined;
  const a = cable ? endpoint(s, cable.a) : null,
    b = cable ? endpoint(s, cable.b) : null;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Modes
          value={mode}
          items={["physical", "logical"]}
          onChange={(v) => set({ mode: v })}
        />
        {mode === "physical" && (
          <Choice
            label={t("topo.traceStart")}
            value={cable?.view_key ?? "none"}
            options={rows.map((c) => ({
              id: c.view_key,
              label: `${endpoint(s, c.a).device?.display_name} / ${endpoint(s, c.a).port?.name} → ${endpoint(s, c.b).device?.display_name ?? "?"}`,
            }))}
            onChange={(v) => set({ trace: v, selected: null })}
          />
        )}
      </div>
      {mode === "logical" ? (
        <div className="topo-surface flex min-h-80 flex-col items-center justify-center gap-4 p-8 text-center">
          <Octagon className="size-8 text-muted-foreground" />
          <h2>UNSUPPORTED</h2>
          <p className="max-w-lg text-muted-foreground">{t("topo.noFib")}</p>
        </div>
      ) : !cable ? (
        <Empty />
      ) : (
        <>
          <div className="topo-surface">
            <Heading
              title={t("topo.route")}
              detail={t("topo.notDirection")}
              action={
                <span className="topo-label">
                  {t("topo." + cable.fact_state)}
                </span>
              }
            />
            <div className="topo-route overflow-x-auto">
              <div className="flex min-w-[660px] items-center justify-center px-8 py-10">
                {[
                  {
                    id: cable.a,
                    name: a?.device?.display_name,
                    sub: a?.port?.name,
                    Icon: Network,
                  },
                  {
                    id: cable.view_key,
                    name: `CN-${cable.view_key.slice(-4)}`,
                    sub:
                      cable.length_mm === null
                        ? "—"
                        : `${cable.length_mm / 1000} m · ${cable.media_type}`,
                    Icon: CableIcon,
                  },
                  {
                    id: cable.b,
                    name: b?.device?.display_name ?? t("topo.missing"),
                    sub: b?.port?.name ?? "?",
                    Icon: cable.b ? Network : Octagon,
                  },
                ].map((n, i) => (
                  <div key={i} className="flex items-center">
                    {i > 0 && (
                      <div
                        className={
                          "h-px w-12 border-t-2 md:w-20 " +
                          (!cable.b && i === 2
                            ? "border-dashed border-warning"
                            : "border-primary")
                        }
                      />
                    )}
                    <Button
                      variant="ghost"
                      disabled={!n.id}
                      className="h-auto min-w-36 flex-col gap-3 p-3"
                      onClick={() => n.id && inspect(n.id)}
                    >
                      <span
                        className={
                          "rounded-full border-2 bg-surface p-4 " +
                          (n.id
                            ? "border-primary text-primary"
                            : "border-warning text-warning")
                        }
                      >
                        <n.Icon className="size-6" />
                      </span>
                      <span className="font-semibold">{n.name}</span>
                      <span className="font-mono text-xs text-muted-foreground">
                        {n.sub}
                      </span>
                    </Button>
                  </div>
                ))}
              </div>
            </div>
            <div className="flex items-center gap-3 border-t bg-muted/40 px-5 py-3 text-xs text-muted-foreground">
              <Octagon className="size-4" />
              {t("topo." + (cable.b ? "stop" : "break"))}
            </div>
          </div>
          <div className="grid gap-4 xl:grid-cols-[280px_minmax(0,1fr)]">
            <div className="topo-surface">
              <Heading title={t("topo.branches")} />
              <p className="px-4 pt-3 text-xs text-muted-foreground">
                {t("topo.independentOnly")}
              </p>
              <div className="max-h-80 space-y-1 overflow-y-auto p-3">
                {a?.device &&
                  members(s, a.device.asset_id).map((c) => (
                    <Button
                      className="h-auto w-full justify-start gap-3 py-3"
                      variant={
                        c.view_key === cable.view_key ? "secondary" : "ghost"
                      }
                      key={c.view_key}
                      onClick={() => set({ trace: c.view_key })}
                    >
                      <GitBranch className="size-4 text-primary" />
                      <span className="text-left">
                        <span className="block font-mono text-xs">
                          {endpoint(s, c.a).port?.name} →{" "}
                          {endpoint(s, c.b).port?.name ?? "?"}
                        </span>
                        <span className="block text-xs text-muted-foreground">
                          CN-{c.view_key.slice(-4)}
                        </span>
                      </span>
                      <ArrowRight className="ml-auto size-3" />
                    </Button>
                  ))}
              </div>
            </div>
            <div className="topo-surface min-w-0">
              <Heading
                title={t("topo.evidence")}
                detail={cable.source_locator}
              />
              <CableTable s={s} rows={[cable]} onSelect={inspect} />
              <div className="px-5 pb-5 text-xs text-muted-foreground">
                {t("topo.unverified")} · {s.snapshot_id}
              </div>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
