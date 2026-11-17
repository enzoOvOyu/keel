import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { Field } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
import {
  ExecutionEnvironmentPicker,
  useExecutionEnvironments,
} from "./ExecutionEnvironment";
import { flowDocument, type FlowTask } from "./document";
const terminal = new Set([
  "SUCCESS",
  "FAILED",
  "KILLED",
  "WARNING",
  "CANCELLED",
]);
type Receipt = components["schemas"]["WorkbenchLaunchReceipt"];
export function ScriptTrial({
  source,
  task,
  project,
  canStop,
  onClose,
}: {
  source: string;
  task: FlowTask;
  project: string;
  canStop: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation(),
    environments = useExecutionEnvironments(project);
  const initial =
    environments.data?.items.find(
      (e) =>
        e.available &&
        (e.image_ref === task.value.containerImage ||
          e.image_tag === task.value.containerImage),
    ) ||
    (task.value.containerImage === undefined
      ? environments.data?.items.find(
          (e) => e.available && e.kind === "container",
        )
      : undefined);
  const [environmentId, setEnvironmentId] = useState(
    initial?.environment_id || "",
  );
  useEffect(() => {
    if (!environmentId && initial) setEnvironmentId(initial.environment_id);
  }, [environmentId, initial]);
  const environment = environments.data?.items.find(
    (e) => e.environment_id === environmentId,
  );
  const root = flowDocument(source).doc.toJS() || {},
    definitions = (root.inputs || []) as {
      id: string;
      type: string;
      required?: boolean;
      defaults?: unknown;
      description?: string;
    }[];
  const [values, setValues] = useState<Record<string, string>>({}),
    [envText, setEnvText] = useState("{}"),
    [filesText, setFilesText] = useState("{}");
  const [expected, setExpected] = useState("0"),
    [expectedText, setExpectedText] = useState(""),
    [resultTab, setResultTab] = useState("stdout");
  const [receipt, setReceipt] = useState<Receipt>(),
    [error, setError] = useState<unknown>();
  const [submissionKey, setSubmissionKey] = useState(() => crypto.randomUUID());
  const [submitted, setSubmitted] = useState<{
    source: string;
    image?: string;
    expected: number;
    text: string;
  }>();
  const receiptQuery = useQuery({
    queryKey: ["flows-wb", project, "trial-receipt", receipt?.request_id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/launches/{request_id}", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { request_id: receipt!.request_id },
          },
        }),
      ),
    enabled:
      !!receipt && !receipt.execution_id && receipt.dispatch_state !== "failed",
    refetchInterval: (q) =>
      q.state.data?.execution_id || q.state.data?.dispatch_state === "failed"
        ? false
        : 2000,
    retry: false,
  });
  const current = receiptQuery.data || receipt,
    id = current?.execution_id || "";
  const execution = useQuery({
    queryKey: ["flows-wb", project, "trial", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
          },
        }),
      ),
    enabled: !!id,
    refetchInterval: (q) =>
      terminal.has(q.state.data?.summary.native_state || "") ? false : 1500,
    retry: false,
  });
  const finished = terminal.has(execution.data?.summary.native_state || "");
  const runs = useQuery({
    queryKey: ["flows-wb", project, "trial-runs", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/task-runs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { limit: 50 },
          },
        }),
      ),
    enabled: !!id && finished,
    retry: false,
  });
  const taskRun = runs.data?.items.find((r) => r.task_id === "script_trial");
  const files = useQuery({
    queryKey: ["flows-wb", project, "trial-files", id, taskRun?.task_run_id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: {
              task_run_id: taskRun!.task_run_id,
              path: "outputFiles",
              limit: 200,
            },
          },
        }),
      ),
    enabled: !!taskRun,
    retry: false,
  });
  const artifacts = useQuery({
    queryKey: ["flows-wb", project, "trial-artifacts", id, files.data],
    queryFn: async ({ signal }) => {
      const read = async (name: string) => {
        const file = files.data?.items.find((f) => f.path === name);
        if (!file?.file_ref) return "";
        const response = await api.GET(
          "/flows/workbench/executions/{execution_id}/file",
          {
            signal,
            params: {
              header: { "X-Project-ID": project },
              path: { execution_id: id },
              query: { file_ref: file.file_ref },
            },
            parseAs: "text",
          },
        );
        // openapi-fetch omits data for a zero-byte response. Empty stdout or
        // stderr is a valid artifact; preserve HTTP errors separately.
        if (!response.response.ok) return unwrap(response);
        return response.data ?? "";
      };
      const [stdout, stderr, result] = await Promise.all([
        read(".keel_stdout.txt"),
        read(".keel_stderr.txt"),
        read(".keel_result.json"),
      ]);
      return {
        stdout,
        stderr,
        result: result
          ? (JSON.parse(result) as Record<string, unknown>)
          : undefined,
      };
    },
    enabled: !!files.data,
    retry: false,
  });
  const logs = useQuery({
    queryKey: ["flows-wb", project, "trial-logs", id, finished],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/logs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { limit: 200 },
          },
        }),
      ),
    enabled: !!id,
    refetchInterval: finished ? false : 2000,
    retry: false,
  });
  const launch = useMutation({
    mutationFn: async (key: string) => {
      const inputs: Record<string, unknown> = {};
      for (const def of definitions) {
        const raw = values[def.id];
        if (raw === undefined) {
          if (def.defaults !== undefined) inputs[def.id] = def.defaults;
          continue;
        }
        if (
          [
            "JSON",
            "ARRAY",
            "OBJECT",
            "INT",
            "FLOAT",
            "BOOLEAN",
            "BOOL",
          ].includes(def.type)
        )
          inputs[def.id] = JSON.parse(raw);
        else inputs[def.id] = raw;
      }
      const environment_variables = JSON.parse(envText),
        files = JSON.parse(filesText);
      for (const value of [environment_variables, files])
        if (
          !value ||
          Array.isArray(value) ||
          typeof value !== "object" ||
          Object.values(value).some((v) => typeof v !== "string")
        )
          throw new Error(t("wb.trialMapInvalid"));
      const expectedCode = Number(expected);
      if (
        !Number.isInteger(expectedCode) ||
        expectedCode < 0 ||
        expectedCode > 255
      )
        throw new Error(t("wb.trialExpectedInvalid"));
      setSubmitted({
        source,
        image: environment?.image_ref,
        expected: expectedCode,
        text: expectedText,
      });
      return unwrap(
        await api.POST("/flows/workbench/script-trials", {
          params: {
            header: {
              "X-Project-ID": project,
              "X-CSRF-Token": "",
              "Idempotency-Key": key,
            },
          },
          body: {
            source,
            task_id: task.id,
            environment_id: environmentId,
            inputs,
            environment_variables,
            files,
          },
        }),
      );
    },
    onSuccess: (v) => {
      setReceipt(v);
      setError(undefined);
    },
    onError: setError,
  });
  const stop = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/flows/workbench/executions/{execution_id}/actions", {
          params: {
            header: {
              "X-Project-ID": project,
              "X-CSRF-Token": "",
              "Idempotency-Key": crypto.randomUUID(),
            },
            path: { execution_id: id },
          },
          body: { action: "kill" },
        }),
      ),
    onSuccess: () => void execution.refetch(),
    onError: setError,
  });
  const exitCode = artifacts.data?.result?.exit_code;
  const matches =
    typeof exitCode === "number" && submitted
      ? exitCode === submitted.expected &&
        (!submitted.text || !!artifacts.data?.stdout.includes(submitted.text))
      : undefined;
  const busy =
    launch.isPending ||
    (!!current && current.dispatch_state !== "failed" && !finished);
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-6xl">
        <DialogHeader>
          <DialogTitle>
            {t("wb.containerTrial")} · {task.id}
          </DialogTitle>
          <DialogDescription>{t("wb.containerTrialHint")}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-5 lg:grid-cols-[340px_minmax(0,1fr)]">
          <div className="space-y-4">
            <ExecutionEnvironmentPicker
              project={project}
              value={environment?.image_ref}
              disabled={busy}
              onChange={(e) => setEnvironmentId(e.environment_id)}
            />
            <section className="space-y-3">
              <h3 className="text-sm font-semibold">{t("wb.trialInputs")}</h3>
              {definitions.length === 0 && (
                <p className="text-xs text-muted-foreground">
                  {t("wb.noInputs")}
                </p>
              )}
              {definitions.map((def) => (
                <Field
                  key={def.id}
                  label={def.id + (def.required ? " *" : "")}
                  help={def.description}
                >
                  <Input
                    disabled={busy}
                    value={
                      values[def.id] ??
                      (def.defaults === undefined
                        ? ""
                        : typeof def.defaults === "string"
                          ? def.defaults
                          : JSON.stringify(def.defaults))
                    }
                    onChange={(e) =>
                      setValues((old) => ({ ...old, [def.id]: e.target.value }))
                    }
                  />
                </Field>
              ))}
            </section>
            <details>
              <summary className="cursor-pointer text-xs font-medium">
                {t("wb.trialEnv")}
              </summary>
              <Field label={t("wb.trialEnv")} help={t("wb.trialEnvHint")}>
                <Textarea
                  className="mt-2 min-h-24 font-mono text-xs"
                  value={envText}
                  disabled={busy}
                  onChange={(e) => setEnvText(e.target.value)}
                />
              </Field>
            </details>
            <details>
              <summary className="cursor-pointer text-xs font-medium">
                {t("wb.trialFiles")}
              </summary>
              <Field label={t("wb.trialFiles")} help={t("wb.trialFilesHint")}>
                <Textarea
                  className="mt-2 min-h-24 font-mono text-xs"
                  value={filesText}
                  disabled={busy}
                  onChange={(e) => setFilesText(e.target.value)}
                />
              </Field>
            </details>
            <Field label={t("wb.trialExpectedExit")}>
              <Input
                type="number"
                min={0}
                max={255}
                value={expected}
                disabled={busy}
                onChange={(e) => setExpected(e.target.value)}
              />
            </Field>
            <Field label={t("wb.trialExpectedText")}>
              <Input
                value={expectedText}
                disabled={busy}
                onChange={(e) => setExpectedText(e.target.value)}
              />
            </Field>
          </div>
          <div className="min-w-0 space-y-4 rounded-md border p-4">
            <h3 className="text-sm font-semibold">{t("wb.trialResult")}</h3>
            <FlowErrorNotice
              error={
                error ||
                receiptQuery.error ||
                execution.error ||
                runs.error ||
                files.error ||
                artifacts.error ||
                logs.error
              }
            />
            {current?.dispatch_state === "failed" && (
              <p role="alert" className="text-sm text-destructive">
                {current.message}
              </p>
            )}
            {!current && (
              <p className="text-sm text-muted-foreground">
                {t("wb.trialReady")}
              </p>
            )}
            {current && !id && current.dispatch_state !== "failed" && (
              <p role="status" className="text-sm text-muted-foreground">
                {t("wb.trialUncertain")}
              </p>
            )}
            {execution.data && (
              <p className="text-xs text-muted-foreground">
                {t("wb.trialEngineState")}:{" "}
                {execution.data.summary.native_state} ·{" "}
                {execution.data.summary.duration_ms === null
                  ? "—"
                  : execution.data.summary.duration_ms + " ms"}
              </p>
            )}
            {typeof exitCode === "number" && (
              <div
                role="status"
                className={
                  "rounded-md border p-3 text-sm " +
                  (matches
                    ? "border-success/40 bg-success/5"
                    : "border-destructive/40 bg-destructive/5")
                }
              >
                <p className="font-medium">
                  {t(matches ? "wb.trialPassed" : "wb.trialMismatch")}
                </p>
                <p className="mt-1">
                  {t("wb.trialActualExit")}: {exitCode} ·{" "}
                  {t("wb.trialExpectedExit")}: {submitted?.expected}
                </p>
              </div>
            )}
            {finished && artifacts.data && !artifacts.data.result && (
              <p role="alert" className="text-sm text-destructive">
                {t("wb.trialNoResult")}
              </p>
            )}
            {submitted && (
              <p className="break-all font-mono text-[11px] text-muted-foreground">
                {submitted.image}
              </p>
            )}
            <Tabs value={resultTab} onValueChange={setResultTab}>
              <TabsList>
                <TabsTrigger value="stdout">stdout</TabsTrigger>
                <TabsTrigger value="stderr">stderr</TabsTrigger>
                <TabsTrigger value="files">
                  {t("wb.trialOutputFiles")}
                </TabsTrigger>
              </TabsList>
            </Tabs>
            {resultTab === "files" ? (
              <div className="space-y-2">
                {files.data?.items.map((file) => (
                  <Button
                    key={file.path}
                    variant="link"
                    className="block h-auto max-w-full break-all whitespace-normal p-0 text-left text-xs"
                    onClick={async () => {
                      try {
                        const blob = unwrap(
                          await api.GET(
                            "/flows/workbench/executions/{execution_id}/file",
                            {
                              params: {
                                header: { "X-Project-ID": project },
                                path: { execution_id: id },
                                query: { file_ref: file.file_ref! },
                              },
                              parseAs: "blob",
                            },
                          ),
                        );
                        const url = URL.createObjectURL(blob),
                          link = document.createElement("a");
                        link.href = url;
                        link.download = file.path;
                        link.click();
                        URL.revokeObjectURL(url);
                      } catch (e) {
                        setError(e);
                      }
                    }}
                  >
                    {file.path}
                  </Button>
                ))}
              </div>
            ) : (
              <pre
                aria-label={resultTab}
                className="h-[340px] overflow-auto rounded-md bg-muted/30 p-3 font-mono text-xs leading-5 whitespace-pre-wrap break-words"
              >
                {artifacts.data?.[
                  resultTab === "stderr" ? "stderr" : "stdout"
                ] ||
                  logs.data?.items
                    .filter((l) =>
                      resultTab === "stderr"
                        ? l.level === "ERROR"
                        : l.level === "INFO",
                    )
                    .map((l) => l.message)
                    .join("\n") ||
                  (busy ? t("wb.trialRunning") : "—")}
              </pre>
            )}
            {id && (
              <a
                className="text-xs text-primary underline"
                href={`/projects/${project}/flows/runs/${id}`}
                target="_blank"
                rel="noreferrer"
              >
                {t("wb.trialExecutionDetail")}
              </a>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("close")}
          </Button>
          {id && !finished && canStop && (
            <Button
              variant="destructive"
              disabled={stop.isPending}
              onClick={() => stop.mutate()}
            >
              {t("wb.trialStop")}
            </Button>
          )}
          <Button
            disabled={busy || !environment?.available}
            onClick={() => {
              const key = current ? crypto.randomUUID() : submissionKey;
              setSubmissionKey(key);
              if (current) setReceipt(undefined);
              setError(undefined);
              launch.mutate(key);
            }}
          >
            {t(current ? "wb.trialAgain" : "wb.trialStart")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
