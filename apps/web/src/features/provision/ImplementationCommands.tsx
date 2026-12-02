import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { ErrorNotice } from "../admin/common";
import type { Scope, S, Words } from "./ExecutionShared";

const selectStyle = "h-9 min-w-0 rounded-md border bg-background px-2 text-sm";
import { Link } from "@/routing";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { executeHeaders } from "./ExecutionShared";
export function ImplementationCommands({
  plan,
  scope,
  cacheKey,
  w,
  complete,
  resultPath,
}: {
  plan: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
  complete: (run: S["ProvisionImplementationRun"]) => void;
  resultPath: (id: string) => string;
}) {
  const preview = useQuery({
    queryKey: [...cacheKey, "implementation-preview", plan],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-plans/{plan_id}/preview", {
          signal,
          params: { path: { plan_id: plan } },
        })
        .then(unwrap),
  });
  const options = useQuery({
    queryKey: [...cacheKey, "ssh-options"],
    enabled: scope.permissions.includes("provision.execute"),
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const advice = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/implementation-plans/{plan_id}/assist", {
          params: { path: { plan_id: plan }, header: csrfHeaders() },
        })
        .then(unwrap),
  });
  const [selected, setSelected] = useState<string[]>([]);
  const [target, setTarget] = useState("");
  const [credential, setCredential] = useState("");
  const [username, setUsername] = useState("");
  const [source, setSource] = useState(false);
  const [retry, setRetry] = useState<{
    body: S["ProvisionImplementationStart"];
    key: string;
  }>();
  const execution = useMutation({
    mutationFn: ({ body, key }: NonNullable<typeof retry>) =>
      api
        .POST("/provision/implementation-plans/{plan_id}/run", {
          params: { path: { plan_id: plan }, header: executeHeaders(key) },
          body,
        })
        .then(unwrap),
    onSuccess: (result) => {
      setRetry(undefined);
      complete(result);
    },
  });
  const nodes = preview.data?.nodes ?? [];
  const node = nodes.find((n) => n.target_id === target) ?? nodes[0];
  const profiles = options.data?.profiles ?? [];
  const profile =
    credential || (profiles.length === 1 ? profiles[0]?.credential_ref : "");
  return (
    <div className="space-y-4">
      <ErrorNotice
        error={
          preview.error || options.error || advice.error || execution.error
        }
      />
      <div className="flex flex-wrap gap-2">
        {scope.permissions.includes("provision.execute") && (
          <Button
            variant="outline"
            disabled={advice.isPending}
            onClick={() => advice.mutate()}
          >
            {w("AI 实施建议", "AI guidance")}
          </Button>
        )}
        <Button
          variant="outline"
          aria-pressed={source}
          onClick={() => setSource(!source)}
        >
          {w("执行脚本", "Execution script")}
        </Button>
      </div>
      {advice.data && (
        <ul className="list-disc space-y-1 pl-5 text-sm">
          {advice.data.suggestions.map((item, i) => (
            <li key={i}>{item}</li>
          ))}
        </ul>
      )}
      <div className="grid gap-3 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <aside className="max-h-[32rem] overflow-auto rounded-lg border bg-card p-2">
          {nodes.map((n) => (
            <div key={n.target_id} className="flex items-center gap-2">
              <input
                type="checkbox"
                aria-label={n.label}
                checked={selected.includes(n.target_id)}
                disabled={!!n.blocked.length || !n.steps.length || !!retry}
                onChange={(e) =>
                  setSelected(
                    e.target.checked
                      ? [...selected, n.target_id]
                      : selected.filter((id) => id !== n.target_id),
                  )
                }
              />
              <Button
                className="min-w-0 justify-start truncate"
                size="sm"
                variant={
                  node?.target_id === n.target_id ? "secondary" : "ghost"
                }
                onClick={() => setTarget(n.target_id)}
              >
                {n.label}
              </Button>
            </div>
          ))}
        </aside>
        <section className="min-w-0 space-y-3 rounded-lg border bg-card p-4">
          <h2 className="font-semibold">{node?.label}</h2>
          {node?.blocked.map((reason) => (
            <p key={reason} className="text-sm text-muted-foreground">
              {reason}
            </p>
          ))}
          {source ? (
            <pre className="max-h-[30rem] overflow-auto rounded-md bg-muted p-3 text-xs">
              {preview.data?.script}
            </pre>
          ) : (
            node?.steps.map((step, i) => (
              <section key={i}>
                <h3 className="text-sm font-medium">{step.kind}</h3>
                <pre className="overflow-auto whitespace-pre-wrap rounded-md bg-muted p-3 text-xs">
                  {step.kind === "service"
                    ? [
                        "systemctl " +
                          step.arguments[2] +
                          " " +
                          step.arguments[0],
                        "systemctl " +
                          step.arguments[1] +
                          " " +
                          step.arguments[0],
                      ].join("\n")
                    : step.kind === "address"
                      ? [
                          "Netplan · " + step.arguments.join(" · "),
                          "netplan generate",
                          "netplan apply",
                        ].join("\n")
                      : step.kind === "host_network"
                        ? [
                            "netplan get",
                            JSON.stringify(
                              JSON.parse(step.arguments[1]!),
                              null,
                              2,
                            ),
                            "netplan generate",
                            "netplan apply",
                            "ip -j address / route / rule",
                          ].join("\n")
                        : step.kind === "host_roce_version"
                          ? [
                              "RDMA CM · RoCEv2",
                              "cma_roce_mode -d <HCA> -p <port> -m 2",
                              step.arguments[1],
                            ].join("\n")
                          : step.kind === "host_roce"
                            ? ["DCB / ECN", step.arguments[1]].join("\n")
                            : step.kind === "runtime_version"
                              ? step.arguments.join(" = ")
                              : step.kind === "driver_package" ||
                                  step.kind === "software_package"
                                ? "apt-get -y --no-remove install " +
                                  step.arguments.join("=")
                                : step.kind === "timezone"
                                  ? "timedatectl set-timezone " +
                                    step.arguments[1]
                                  : step.kind === "service_state"
                                    ? "systemctl " +
                                      (step.arguments[1] === "active"
                                        ? "start"
                                        : "stop") +
                                      " " +
                                      step.arguments[0]
                                    : step.arguments.join(" ")}
                  {"\n"}
                  {step.readback.join(" ")}
                </pre>
              </section>
            ))
          )}
          {preview.isPending && (
            <p>{w("生成逐机命令…", "Generating server commands…")}</p>
          )}
        </section>
      </div>
      {scope.permissions.includes("provision.execute") && (
        <form
          className="flex flex-wrap items-center gap-2 border-t pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!preview.data) return;
            const attempt = retry ?? {
              key: crypto.randomUUID(),
              body: {
                target_ids: [...selected].sort(),
                credential_ref: profile,
                username,
                script_sha256: preview.data.script_sha256,
              },
            };
            setRetry(attempt);
            execution.mutate(attempt);
          }}
        >
          <select
            required
            className={selectStyle}
            aria-label={w("SSH 执行配置", "SSH profile")}
            disabled={!!retry}
            value={profile}
            onChange={(e) => setCredential(e.target.value)}
          >
            <option value="">{w("SSH 执行配置", "SSH profile")}</option>
            {profiles.map((p) => (
              <option key={p.credential_ref} value={p.credential_ref}>
                {p.name}
              </option>
            ))}
          </select>
          <Input
            required
            className="max-w-44"
            disabled={!!retry}
            aria-label={w("SSH 用户", "SSH username")}
            placeholder={w("SSH 用户", "SSH username")}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
          <Button
            disabled={
              !selected.length ||
              !profile ||
              execution.isPending ||
              !preview.data
            }
          >
            {retry
              ? w("重新提交同一请求", "Retry same request")
              : w("确认执行", "Confirm execution")}{" "}
            · {selected.length}
          </Button>
          {retry && !execution.isPending && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => setRetry(undefined)}
            >
              {w("返回编辑", "Return to editing")}
            </Button>
          )}
          {execution.data && (
            <Button type="button" variant="outline" asChild>
              <Link to={resultPath(execution.data.run_id)}>
                {w("查看结果", "View results")}
              </Link>
            </Button>
          )}
        </form>
      )}
    </div>
  );
}
