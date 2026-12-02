import { useEffect, useMemo, useState } from "react";
import type { editor } from "monaco-editor";
import { Braces, FileCode2 } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { CodeEditor } from "../flows/CodeEditor";
import type { S, Words } from "./ExecutionShared";
import { stageInfo, type Stage } from "./WorkbenchControls";
import "./execution-artifact.css";

const categoryNames: Record<string, [string, string]> = {
  apt_packages: ["软件包与版本", "Package versions"],
  kernel: ["启动内核", "Boot kernel"],
  driver_module: ["GPU 驱动模块", "GPU driver module"],
  gpu_inventory: ["GPU 核验", "GPU inventory"],
  runtime_version: ["运行版本", "Runtime versions"],
  host_network_batch: ["接口、地址与路由", "Interfaces, addresses & routes"],
  host_network: ["网络接口", "Interface configuration"],
  host_roce_version: ["RoCEv2 模式", "RoCEv2 mode"],
  host_roce: ["RoCE QoS", "RoCE QoS"],
  rdma_binding: ["GPU / RDMA 绑定", "GPU / RDMA binding"],
  volume: ["数据卷与挂载", "Volumes & mounts"],
  module: ["开机模块", "Boot modules"],
  startup_script: ["启动脚本", "Startup script"],
  ntp: ["时间同步", "Time synchronization"],
  dns: ["DNS", "DNS"],
  timezone: ["时区", "Time zone"],
  sysctl: ["系统参数", "System parameters"],
  service: ["系统服务", "System services"],
  service_state: ["服务状态", "Service state"],
  driver_package: ["驱动包", "Driver package"],
  software_package: ["软件包", "Software package"],
};

export function FlowsExecutionArtifact({
  artifact,
  script,
  stage,
  changeRound,
  w,
}: {
  artifact: S["ProvisionFlowsArtifact"];
  script: string;
  stage: Stage;
  changeRound: (round: number) => void;
  w: Words;
}) {
  const [tab, setTab] = useState<"input" | "script">("script");
  const [chosen, choose] = useState("");
  const [editor, setEditor] = useState<editor.IStandaloneCodeEditor | null>(
    null,
  );
  const categories = useMemo(
    () => [...new Set(artifact.sections.map((s) => s.kind))],
    [artifact.sections],
  );
  const active = categories.includes(chosen) ? chosen : categories[0];
  const value = tab === "script" ? script : artifact.input_json;
  useEffect(() => {
    if (!editor || !active) return;
    const collection = editor.createDecorationsCollection();
    const highlight = () => {
      if (editor.getModel()?.getValue() !== value) return;
      const seen = new Set<number>();
      const locations = artifact.sections
        .filter((s) => s.kind === active)
        .flatMap((s) => {
          const start = tab === "script" ? s.script_start : s.input_start;
          const end = tab === "script" ? s.script_end : s.input_end;
          if (!start || !end || seen.has(start)) return [];
          seen.add(start);
          return [
            {
              startLineNumber: start,
              startColumn: 1,
              endLineNumber: end,
              endColumn: 1,
            },
          ];
        });
      collection.set(
        locations.map((range) => ({
          range,
          options: {
            isWholeLine: true,
            className: "provision-artifact-highlight",
            linesDecorationsClassName: "provision-artifact-gutter",
          },
        })),
      );
      const first = locations[0];
      if (first) editor.revealLineNearTop(first.startLineNumber);
    };
    highlight();
    const changed = editor.onDidChangeModelContent(highlight);
    return () => {
      changed.dispose();
      collection.clear();
    };
  }, [active, artifact.sections, editor, tab, value]);

  if (!artifact.rounds.length)
    return (
      <p className="py-3 text-sm text-muted-foreground" role="status">
        {w(
          "本机在此阶段没有已编制的操作。",
          "No operations are planned for this server in this stage.",
        )}
      </p>
    );

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-medium text-sm">
          {w(stageInfo[stage].label[0], stageInfo[stage].label[1])}
        </h3>
        {artifact.rounds.length > 1 && (
          <div
            role="group"
            aria-label={w("执行轮次", "Execution rounds")}
            className="flex flex-wrap gap-1"
          >
            {artifact.rounds.map((r) => (
              <Button
                key={r}
                size="sm"
                variant={r === artifact.round ? "secondary" : "ghost"}
                aria-pressed={r === artifact.round}
                onClick={() => changeRound(r)}
              >
                {w("轮次", "Round")} {r}
              </Button>
            ))}
          </div>
        )}
      </div>
      <div
        role="group"
        aria-label={w("Flows 执行内容", "Flows execution content")}
        className="flex flex-wrap gap-1 border-b pb-2"
      >
        <Button
          size="sm"
          variant={tab === "script" ? "secondary" : "ghost"}
          aria-pressed={tab === "script"}
          onClick={() => setTab("script")}
        >
          <FileCode2 />
          {w("Python 执行脚本", "Python execution script")}
        </Button>
        <Button
          size="sm"
          variant={tab === "input" ? "secondary" : "ghost"}
          aria-pressed={tab === "input"}
          onClick={() => setTab("input")}
        >
          <Braces />
          {w("本机执行输入", "Server input")}
        </Button>
      </div>
      <div
        role="group"
        aria-label={w("配置类别", "Configuration categories")}
        className="flex flex-wrap gap-1"
      >
        {categories.map((kind) => (
          <Button
            key={kind}
            size="sm"
            variant={kind === active ? "outline" : "ghost"}
            aria-pressed={kind === active}
            onClick={() => {
              choose(kind);
              if (
                tab === "script" &&
                !artifact.sections.some(
                  (s) => s.kind === kind && s.script_start,
                )
              ) {
                setTab("input");
              }
            }}
            className={
              kind === active
                ? "border-primary/45 bg-primary/5 text-primary"
                : "text-muted-foreground"
            }
          >
            {categoryNames[kind] ? w(...categoryNames[kind]) : kind}
          </Button>
        ))}
      </div>
      <div className="overflow-hidden rounded-md border">
        <div className="flex items-center justify-between gap-2 border-b bg-muted/40 px-3 py-1.5 font-mono text-xs text-muted-foreground">
          <span
            title={
              tab === "input"
                ? w(
                    "执行时补入任务、派发与启动标识。",
                    "Run, dispatch and boot identities are added at execution.",
                  )
                : undefined
            }
          >
            {tab === "script"
              ? "script.content · Python"
              : "targets[].input · JSON"}
          </span>
          {tab === "script" && (
            <span title={"SHA-256 " + artifact.script_sha256}>
              sha256 {artifact.script_sha256.slice(0, 12)}
            </span>
          )}
        </div>
        <div className="h-[clamp(18rem,49vh,42rem)]">
          <CodeEditor
            language={tab === "script" ? "python" : "json"}
            value={value}
            onMount={(instance) => setEditor(instance)}
            options={{
              readOnly: true,
              domReadOnly: true,
              folding: false,
              renderLineHighlight: "none",
              wordWrap: "on",
              stickyScroll: { enabled: false },
              ariaLabel: w("Flows 执行内容", "Flows execution content"),
            }}
          />
        </div>
      </div>
    </div>
  );
}
