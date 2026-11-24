import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { ErrorNotice } from "./common";

export function RAGFlowDiagnostics() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [gpu, setGPU] = useState("");
  const [question, setQuestion] = useState("");
  const check = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/admin/ai/kickoff-ragflow/diagnostics", {
          params: { header: csrfHeaders() },
          body: { gpu_model: gpu.trim(), question: question.trim() },
        }),
      ),
  });
  const state = check.data;
  const status = {
    not_configured: w("未启用", "Not configured"),
    connected: w(
      "已连接 · 尚无启用的知识索引",
      "Connected · No enabled knowledge index",
    ),
    ready: w("已连接", "Connected"),
    no_match: w("没有命中已审核文档", "No approved documents matched"),
    failed: w("连接或检索失败", "Connection or retrieval failed"),
  };
  return (
    <section className="space-y-4 rounded-xl border bg-card p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">
          {w("资料识别 · RAGFlow 检索", "Document recognition · RAGFlow")}
        </h3>
        {state && (
          <Badge variant="secondary">
            {status[state.status]} · {state.version}
          </Badge>
        )}
      </div>
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          check.mutate();
        }}
      >
        <div className="min-w-32 space-y-1.5">
          <Label htmlFor="rag-gpu">{w("GPU 型号", "GPU model")}</Label>
          <Input
            id="rag-gpu"
            value={gpu}
            maxLength={60}
            onChange={(event) => setGPU(event.target.value)}
            placeholder="B300"
          />
        </div>
        <div className="min-w-52 flex-1 space-y-1.5">
          <Label htmlFor="rag-question">
            {w("技术问题", "Technical question")}
          </Label>
          <Input
            id="rag-question"
            value={question}
            maxLength={400}
            onChange={(event) => setQuestion(event.target.value)}
          />
        </div>
        <Button type="submit" disabled={check.isPending}>
          {check.isPending
            ? w("检查中…", "Checking…")
            : question.trim()
              ? w("测试检索", "Test retrieval")
              : w("检查连接", "Check connection")}
        </Button>
      </form>
      {check.isError && <ErrorNotice error={check.error} />}
      {state && (
        <div aria-live="polite" className="space-y-3">
          {state.error_code && (
            <p className="text-sm text-destructive">{state.error_code}</p>
          )}
          {!!Object.keys(state.dataset_chunks ?? {}).length && (
            <dl className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {Object.entries(state.dataset_chunks ?? {}).map(
                ([dataset, chunks]) => (
                  <div
                    key={dataset}
                    className="rounded-md bg-muted/50 px-3 py-2"
                  >
                    <dt className="text-xs text-muted-foreground">{dataset}</dt>
                    <dd className="text-sm">
                      {chunks < 0
                        ? w("Dataset 未找到", "Dataset missing")
                        : w(`${chunks} 个索引片段`, `${chunks} indexed chunks`)}
                    </dd>
                  </div>
                ),
              )}
            </dl>
          )}
          {state.hits?.map((hit) => (
            <details
              className="rounded-md border px-3 py-2"
              key={`${hit.dataset_id}:${hit.chunk_id}`}
            >
              <summary className="cursor-pointer text-sm font-medium">
                {hit.title}
              </summary>
              <p className="mt-2 whitespace-pre-wrap break-words text-sm">
                {hit.text}
              </p>
              <p className="mt-2 break-all font-mono text-xs text-muted-foreground">
                {hit.document_id} · {hit.chunk_id}
              </p>
            </details>
          ))}
        </div>
      )}
    </section>
  );
}
