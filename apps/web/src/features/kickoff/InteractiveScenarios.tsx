import { Link, useSearchParams } from "@/routing";
import { TopologyPreparation } from "./TopologyPreparation";
import { useTranslation } from "react-i18next";
import { ArrowRight, Network, Server, Workflow } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
  CardFooter,
} from "@keel/ui/components/card";
import { KickoffLayout } from "./Layout";
export function InteractiveScenarios() {
  const [params] = useSearchParams();
  const back = new URLSearchParams(params);
  back.set("step", "review");
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scenarios = [
    {
      key: "topology",
      title: w("拓扑准备", "Topology preparation"),
      name: "Topology",
      icon: Workflow,
      description: w(
        "准备设备、端口、端接与机柜信息，让五个拓扑视图消费同一套工程事实。",
        "Prepare devices, ports, connections and racks for five views of shared engineering facts.",
      ),
      scope: w(
        "全局拓扑 · 网络架构 · 物理布线 · 链路追踪 · 机柜详情",
        "Global topology · Network architecture · Physical cabling · Link tracing · Rack detail",
      ),
      available: true,
    },
    {
      key: "fabric",
      title: w("网络实施准备", "Network implementation preparation"),
      name: "Fabric",
      icon: Network,
      description: w(
        "围绕网络实施补充网络规划、接口映射与 IP 信息。",
        "Prepare network plans, interface mappings and IP information for network implementation.",
      ),
      scope: w(
        "网络规划 · 接口映射 · IP 计划",
        "Network plans · Interface mappings · IP plans",
      ),
      available: false,
    },
    {
      key: "provisioning",
      title: w("装机准备", "Provisioning preparation"),
      name: "Provision",
      icon: Server,
      description: w(
        "围绕装机目标补充设备组、系统与软件配置要求。",
        "Prepare device groups, system targets and software configuration requirements for provisioning.",
      ),
      scope: w(
        "设备组 · 系统镜像 · 固件与软件要求",
        "Device groups · System images · Firmware and software requirements",
      ),
      available: false,
    },
  ];
  return (
    <KickoffLayout
      title={w("场景准备", "Scenario preparation")}
      description={w(
        "复用本项目已确认入库的工程规划和型号配置，分别准备三个消费场景。",
        "Reuse the committed engineering plan and model configurations to prepare three consumer scenarios.",
      )}
    >
      <Button variant="ghost" size="sm" asChild>
        <Link to={`/kickoff/interactive?${back}`}>
          {w("返回集中核查", "Back to engineering review")}
        </Link>
      </Button>
      <div className="grid gap-5 lg:grid-cols-2">
        {scenarios.map((s) => (
          <Card
            key={s.key}
            className={
              s.available
                ? "lg:col-span-2 lg:grid lg:grid-cols-[1fr_1fr]"
                : "h-full"
            }
          >
            <CardHeader>
              <div className="mb-3 flex items-center justify-between gap-3">
                <s.icon className="size-5 text-muted-foreground" />
                <Badge variant={s.available ? "secondary" : "outline"}>
                  {s.available
                    ? w("工作台已开放", "Workbench available")
                    : w("尚未开放", "Not yet available")}
                </Badge>
              </div>
              <p className="text-xs font-medium text-muted-foreground">
                {s.name}
              </p>
              <CardTitle className="text-lg">{s.title}</CardTitle>
              <CardDescription className="leading-6">
                {s.description}
              </CardDescription>
            </CardHeader>
            <CardContent className="flex-1">
              <p className="border-t pt-4 text-xs leading-6 text-muted-foreground">
                {s.scope}
              </p>
            </CardContent>
            <CardFooter
              className={
                s.available ? "lg:col-span-2 lg:justify-end border-t pt-5" : ""
              }
            >
              {s.available ? (
                <Button asChild className="w-full sm:w-auto">
                  <Link
                    to={`/kickoff/interactive/scenarios/topology?${params}`}
                  >
                    {w("进入拓扑准备", "Open topology preparation")}
                    <ArrowRight className="size-4" />
                  </Link>
                </Button>
              ) : (
                <Button variant="outline" disabled className="w-full">
                  {w("后续阶段开放", "Available in a later phase")}
                </Button>
              )}
            </CardFooter>
          </Card>
        ))}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-muted/20 px-5 py-4">
        <p className="text-sm text-muted-foreground">
          {w(
            "识别结果是三个场景共同的来源，补录围绕各场景实际缺口展开。",
            "Recognition results are shared across scenarios. Each preparation focuses on its actual remaining gaps.",
          )}
        </p>
        <Button variant="ghost" size="sm" asChild>
          <Link to="/kickoff/results">
            {w("查看识别结果", "View recognition results")}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      </div>
    </KickoffLayout>
  );
}

export function InteractiveTopologyPreparation() {
  const [params] = useSearchParams();
  const review = new URLSearchParams(params);
  review.set("step", "review");
  review.delete("panel");
  const tasks = new URLSearchParams(params);
  tasks.set("panel", "tasks");
  tasks.set("task_kind", "preparation");
  return (
    <TopologyPreparation
      navigation={{
        scenarios: `/kickoff/interactive/scenarios?${params}`,
        review: `/kickoff/interactive?${review}`,
        tasks: `/kickoff/interactive?${tasks}`,
      }}
    />
  );
}
