import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { Loader2, Plus } from "lucide-react";
import { useCan } from "../auth/session";
import { ErrorNotice, Field, Section, Status } from "./common";
type S = components["schemas"];
export function ProviderModels({
  providerId,
  providerEnabled,
}: {
  providerId: string;
  providerEnabled: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const can = useCan();
  const cache = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const key = ["admin", "provider-models", providerId, cursor];
  const models = useQuery({
    queryKey: key,
    enabled: can("platform.ai.models.read"),
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/models", {
          params: { query: { provider_id: providerId, cursor, limit: 50 } },
        }),
      ),
  });
  const profiles = useQuery({
    queryKey: ["admin", "ai-task-profiles"],
    enabled: can("platform.ai.routing.read"),
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/task-profiles", {
          params: { query: { limit: 200 } },
        }),
      ),
  });
  const [editing, setEditing] = useState<S["Model"] | "new" | null>(null);
  const [name, setName] = useState("");
  const [context, setContext] = useState(8192);
  const [output, setOutput] = useState(2048);
  const refresh = () => cache.invalidateQueries({ queryKey: ["admin"] });
  const save = useMutation({
    mutationFn: async () => {
      const body = {
        provider_id: providerId,
        provider_model_name: name.trim(),
        context_limit: context,
        output_limit: output,
        enabled: false,
      };
      if (editing && editing !== "new")
        return unwrap(
          await api.PATCH("/admin/ai/models/{model_id}", {
            params: {
              path: { model_id: editing.model_id },
              header: {
                ...csrfHeaders(),
                "If-Match": String(editing.revision),
              },
            },
            body,
          }),
        );
      return unwrap(
        await api.POST("/admin/ai/models", {
          params: { header: csrfHeaders() },
          body,
        }),
      );
    },
    onSuccess: () => {
      setEditing(null);
      void refresh();
    },
  });
  const test = useMutation({
    mutationFn: async (model: S["Model"]) =>
      unwrap(
        await api.POST("/admin/ai/providers/{provider_id}/models/test", {
          params: { path: { provider_id: providerId }, header: csrfHeaders() },
          body: { model_id: model.model_id },
        }),
      ),
    onSettled: refresh,
  });
  const toggle = useMutation({
    mutationFn: async (model: S["Model"]) =>
      unwrap(
        await api.PATCH("/admin/ai/models/{model_id}", {
          params: {
            path: { model_id: model.model_id },
            header: { ...csrfHeaders(), "If-Match": String(model.revision) },
          },
          body: {
            provider_id: providerId,
            provider_model_name: model.provider_model_name,
            context_limit: model.context_limit,
            output_limit: model.output_limit,
            enabled: !model.enabled,
          },
        }),
      ),
    onSuccess: refresh,
  });
  const bind = useMutation({
    mutationFn: async ({
      profile,
      model,
    }: {
      profile: S["TaskProfile"];
      model: S["Model"] | null;
    }) =>
      unwrap(
        await api.PUT("/admin/ai/task-profiles/{task_profile}", {
          params: {
            path: { task_profile: profile.task_profile },
            header: { ...csrfHeaders(), "If-Match": String(profile.revision) },
          },
          body: {
            primary_model_id: model?.model_id ?? null,
            fallback_model_id:
              model && profile.fallback_model_id === model.model_id
                ? null
                : profile.fallback_model_id,
            max_tokens: profile.max_tokens,
            timeout_seconds: profile.timeout_seconds,
            per_import_budget: profile.per_import_budget,
            allowed_data_classes:
              profile.allowed_data_classes as S["TaskProfileWrite"]["allowed_data_classes"],
          },
        }),
      ),
    onSuccess: refresh,
  });
  const open = (model: S["Model"] | "new") => {
    save.reset();
    setEditing(model);
    setName(model === "new" ? "" : model.provider_model_name);
    setContext(model === "new" ? 8192 : (model.context_limit ?? 8192));
    setOutput(model === "new" ? 2048 : (model.output_limit ?? 2048));
  };
  return (
    <div className="border-t py-6">
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-semibold">
          {w("推理模型与模块接入", "Inference models and module integrations")}
        </h2>
        <div className="flex flex-wrap gap-2">
          {can("platform.ai.providers.manage") && (
            <Button variant="outline" asChild>
              <Link
                to={`/admin/ai/providers?tab=embedding&provider_id=${providerId}`}
              >
                {w("配置向量模型", "Configure embedding")}
              </Link>
            </Button>
          )}
          {can("platform.ai.models.manage") && (
            <Button variant="outline" onClick={() => open("new")}>
              <Plus />
              {w("添加推理模型", "Add inference model")}
            </Button>
          )}
        </div>
      </div>
      <ErrorNotice
        error={
          models.error ||
          test.error ||
          toggle.error ||
          bind.error ||
          profiles.error
        }
      />
      {models.isPending && can("platform.ai.models.read") && (
        <Loader2 className="animate-spin" />
      )}
      {models.data?.items.length === 0 && (
        <p className="py-5 text-sm text-muted-foreground">
          {w(
            "尚未配置模型。添加服务商实际接受的模型名称。",
            "Add the model identifier accepted by your provider.",
          )}
        </p>
      )}
      <div className="space-y-5">
        {models.data?.items.map((model) => (
          <div key={model.model_id} className="rounded-lg border p-5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <h3 className="font-medium">{model.provider_model_name}</h3>
                <Status value={model.test_status} />
                {model.enabled && (
                  <Badge variant="secondary">{w("已启用", "Enabled")}</Badge>
                )}
              </div>
              {can("platform.ai.models.manage") && (
                <div className="flex flex-wrap gap-2">
                  <Button variant="ghost" onClick={() => open(model)}>
                    {w("编辑", "Edit")}
                  </Button>
                  <Button
                    variant="outline"
                    disabled={
                      test.isPending || !can("platform.ai.providers.manage")
                    }
                    onClick={() => test.mutate(model)}
                  >
                    {test.isPending &&
                    test.variables?.model_id === model.model_id ? (
                      <Loader2 className="animate-spin" />
                    ) : null}
                    {w("测试推理", "Test inference")}
                  </Button>
                  <Button
                    variant="outline"
                    disabled={
                      toggle.isPending ||
                      (!model.enabled && model.test_status !== "passed")
                    }
                    onClick={() => toggle.mutate(model)}
                  >
                    {model.enabled ? w("停用", "Disable") : w("启用", "Enable")}
                  </Button>
                </div>
              )}
            </div>
            <p className="mt-2 text-xs text-muted-foreground">
              {w("上下文预算", "Context budget")} {model.context_limit} ·{" "}
              {w("输出上限", "Output limit")} {model.output_limit} tokens
            </p>
            <div className="mt-4 divide-y">
              {profiles.data?.items.map((profile) => (
                <div
                  key={profile.task_profile}
                  className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                >
                  <span>
                    {profile.task_profile === "flows.authoring"
                      ? w("Flows · 流程 AI 助手", "Flows · Authoring assistant")
                      : profile.task_profile === "fabric.planning"
                        ? w(
                            "Fabric · 工程方案建议",
                            "Fabric · Engineering advice",
                          )
                        : profile.task_profile === "fabric.diagnostics"
                          ? w(
                              "Fabric · 实施失败诊断",
                              "Fabric · Failure diagnosis",
                            )
                          : profile.task_profile ===
                              "kickoff.interactive_engineering_plan"
                            ? w(
                                "Kickoff · 交互式工程规划",
                                "Kickoff · Interactive engineering planning",
                              )
                            : profile.task_profile}
                    {profile.task_profile ===
                      "kickoff.interactive_engineering_plan" && (
                      <span className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                        {w(
                          "共用能力 · 施工图识别",
                          "Shared capability · Drawing recognition",
                        )}
                        <Badge variant="outline" className="font-normal">
                          {profile.primary_model_id === model.model_id ||
                          profile.fallback_model_id === model.model_id
                            ? providerEnabled &&
                              model.enabled &&
                              model.test_status === "passed"
                              ? w("路由已启用", "Route enabled")
                              : w("当前模型不可用", "Model unavailable")
                            : profile.primary_model_id ||
                                profile.fallback_model_id
                              ? w("使用已绑定模型", "Uses the assigned model")
                              : w("未配置模型", "No model assigned")}
                        </Badge>
                      </span>
                    )}
                  </span>
                  {profile.primary_model_id === model.model_id ? (
                    <div className="flex items-center gap-2">
                      <Badge variant="outline">
                        {w("当前主模型", "Primary model")}
                      </Badge>
                      {can("platform.ai.routing.manage") && (
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={bind.isPending}
                          onClick={() => bind.mutate({ profile, model: null })}
                        >
                          {w("取消使用", "Stop using")}
                        </Button>
                      )}
                    </div>
                  ) : (
                    can("platform.ai.routing.manage") && (
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={
                          bind.isPending ||
                          !model.enabled ||
                          model.test_status !== "passed"
                        }
                        onClick={() => bind.mutate({ profile, model })}
                      >
                        {w("使用此模型", "Use this model")}
                      </Button>
                    )
                  )}
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
      {models.data?.has_more && (
        <Button
          variant="outline"
          onClick={() => setCursor(models.data?.next_cursor ?? undefined)}
        >
          {w("下一页", "Next page")}
        </Button>
      )}
      {cursor && (
        <Button variant="ghost" onClick={() => setCursor(undefined)}>
          {w("返回首页", "First page")}
        </Button>
      )}
      <Dialog
        open={editing !== null}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setEditing(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {editing === "new"
                ? w("添加模型", "Add model")
                : w("编辑模型", "Edit model")}
            </DialogTitle>
          </DialogHeader>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              save.mutate();
            }}
          >
            <Section>
              <Field
                label={w("模型名称（API 标识）", "Model name (API identifier)")}
              >
                <Input
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </Field>
              <Field
                label={w("请求上下文上限（tokens）", "Context budget (tokens)")}
              >
                <Input
                  type="number"
                  min={256}
                  max={1000000}
                  value={context}
                  onChange={(e) => setContext(Number(e.target.value))}
                />
              </Field>
              <Field label={w("输出上限（tokens）", "Output limit (tokens)")}>
                <Input
                  type="number"
                  min={16}
                  max={32768}
                  value={output}
                  onChange={(e) => setOutput(Number(e.target.value))}
                />
              </Field>
            </Section>
            <ErrorNotice error={save.error} />
            <DialogFooter className="mt-4">
              <Button type="submit" disabled={save.isPending}>
                {save.isPending && <Loader2 className="animate-spin" />}
                {w("保存模型", "Save model")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
