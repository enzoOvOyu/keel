import { Link, Navigate, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { useTranslation } from "react-i18next";
import { Network, Server, Workflow, Clock3 } from "lucide-react";
import { Badge } from "@keel/ui/components/badge";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { FabricPreparation } from "./FabricPreparation";
import { TopologyPreparation } from "./TopologyPreparation";

export function ScenarioPreparationWorkspace({
  sourceImport = false,
}: { sourceImport?: boolean } = {}) {
  const [params, setParams] = useSearchParams();
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const selected = ["topology", "fabric", "provisioning"].includes(
    params.get("scenario") || "",
  )
    ? params.get("scenario")!
    : "topology";
  const target = (changes: Record<string, string>) => {
    const next = new URLSearchParams(params);
    next.delete("panel");
    next.delete("task_kind");
    for (const [key, value] of Object.entries(changes)) next.set(key, value);
    return `/kickoff/interactive?${next}`;
  };
  const scenarios = [
    {
      key: "topology",
      title: w("拓扑准备", "Topology preparation"),
      product: "Topology",
      icon: Workflow,
      summary: w("设备、位置与端接", "Devices, placement & connections"),
      description: sourceImport
        ? w(
            "复用已识别资料与已入库工程事实，整理五个拓扑工作区真正缺少的信息。",
            "Reuse recognized sources and committed engineering facts to prepare the five topology workspaces.",
          )
        : w(
            "复用已入库的规划事实，补齐五个拓扑工作区真正缺少的信息。",
            "Reuse committed planning facts and complete the gaps required by the five topology workspaces.",
          ),
      available: true,
    },
    {
      key: "fabric",
      title: w("网络实施准备", "Network preparation"),
      product: "Fabric",
      icon: Network,
      summary: w("计算实施缺项", "Check implementation gaps"),
      description: w(
        "计算 Fabric 实施所需的信息缺项。",
        "Identify information gaps for Fabric implementation.",
      ),
      available: true,
    },
    {
      key: "provisioning",
      title: w("装机准备", "Provisioning preparation"),
      product: "Provision",
      icon: Server,
      summary: w("设备组与装机配置", "Device groups & installation"),
      description: w(
        "围绕装机目标准备设备组、系统镜像、固件和软件配置要求。",
        "Prepare device groups, OS images, firmware and software requirements for installation.",
      ),
      available: false,
    },
  ];
  return (
    <Tabs
      orientation="vertical"
      value={selected}
      onValueChange={(value) =>
        setParams(
          (old) => {
            const next = new URLSearchParams(old);
            next.set("scenario", value);
            return next;
          },
          { replace: true },
        )
      }
      className="grid items-start gap-5 lg:grid-cols-[248px_minmax(0,1fr)]"
    >
      <TabsList
        aria-label={w("消费场景", "Consumer scenarios")}
        className="grid h-auto w-full grid-cols-1 gap-3 bg-transparent p-0 sm:grid-cols-3 lg:flex lg:flex-col"
      >
        {scenarios.map((s) => (
          <TabsTrigger
            key={s.key}
            value={s.key}
            className="h-auto w-full justify-start whitespace-normal rounded-xl border border-border bg-card p-4 text-left shadow-none transition-colors hover:border-primary/40 data-[state=active]:border-primary/50 data-[state=active]:bg-primary/5 data-[state=active]:shadow-none"
          >
            <div className="w-full">
              <div className="mb-4 flex items-center justify-between gap-2">
                <s.icon className="size-5 text-primary" />
                <span className="text-[11px] font-medium text-muted-foreground">
                  {s.product}
                </span>
              </div>
              <div className="text-sm font-semibold">{s.title}</div>
              <div className="mt-1.5 text-xs leading-5 text-muted-foreground">
                {s.summary}
              </div>
              <div className="mt-4 flex items-center gap-1.5 text-[11px] text-muted-foreground">
                {s.available ? (
                  <>
                    <span className="size-1.5 rounded-full bg-primary" />
                    {w("可准备", "Available")}
                  </>
                ) : (
                  <>
                    <Clock3 className="size-3" />
                    {w("后续开放", "Coming later")}
                  </>
                )}
              </div>
            </div>
          </TabsTrigger>
        ))}
      </TabsList>
      {scenarios.map((s) => (
        <TabsContent
          key={s.key}
          value={s.key}
          className="mt-0 min-w-0 space-y-5"
        >
          {s.key !== "fabric" && (
            <section className="rounded-xl border bg-card px-5 py-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="font-semibold">{s.title}</h2>
                <div className="flex items-center gap-2">
                  {sourceImport && s.key === "topology" && (
                    <Button variant="outline" size="sm" asChild>
                      <Link to="/kickoff/results">
                        {w("识别工作区", "Recognition workspace")}
                      </Link>
                    </Button>
                  )}
                  <Badge variant="outline">{s.product}</Badge>
                </div>
              </div>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">
                {s.description}
              </p>
            </section>
          )}
          {s.key === "topology" ? (
            <TopologyPreparation
              embedded
              navigation={
                sourceImport
                  ? undefined
                  : {
                      scenarios: target({
                        step: "scenarios",
                        scenario: "topology",
                      }),
                      review: target({ step: "review" }),
                      tasks: target({
                        step: "scenarios",
                        panel: "tasks",
                        task_kind: "preparation",
                      }),
                    }
              }
            />
          ) : s.key === "fabric" ? (
            <FabricPreparation
              generation={
                sourceImport ? undefined : params.get("generation") || undefined
              }
              input={
                sourceImport ? "/kickoff/results" : target({ step: "input" })
              }
              review={
                sourceImport
                  ? "/kickoff/results"
                  : target({ step: "review", review_tab: "connections" })
              }
            />
          ) : (
            <section className="rounded-xl border bg-card p-7">
              <div className="mb-5 flex items-center gap-3">
                <div className="rounded-lg bg-muted p-3">
                  <s.icon className="size-5 text-muted-foreground" />
                </div>
                <div>
                  <h3 className="text-sm font-semibold">
                    {w(
                      "此场景准备尚未开放",
                      "This preparation is not yet available",
                    )}
                  </h3>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {w(
                      "已入库的工程规划继续保留，无需重新录入。",
                      "Committed engineering plans remain available; no re-entry is needed.",
                    )}
                  </p>
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                {[
                  w("设备组", "Device groups"),
                  w("系统镜像", "OS images"),
                  w("固件与软件要求", "Firmware & software"),
                ].map((label) => (
                  <Badge key={label} variant="secondary">
                    {label}
                  </Badge>
                ))}
              </div>
            </section>
          )}
        </TabsContent>
      ))}
    </Tabs>
  );
}

export function InteractiveScenarioWorkspace() {
  return <ScenarioPreparationWorkspace />;
}

// 历史入口回到第四步，保留原项目、方案及版本参数。
function ScenarioRedirect({ topology = false }: { topology?: boolean }) {
  const [params] = useSearchParams();
  const next = new URLSearchParams(params);
  next.set("step", "scenarios");
  next.delete("panel");
  if (topology) next.set("scenario", "topology");
  return <Navigate to={`/kickoff/interactive?${next}`} replace />;
}
export function InteractiveScenarios() {
  return <ScenarioRedirect />;
}
export function InteractiveTopologyPreparation() {
  return <ScenarioRedirect topology />;
}
