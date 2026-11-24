import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm, Controller } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useTranslation } from "react-i18next";
import { Link } from "@/routing";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, Field } from "./common";

const settingsKey = ["admin", "ragflow-embedding"];
const fields = z.object({
  provider_id: z.uuid(),
  model_name: z.string().trim().min(1).max(255),
  max_input_tokens: z
    .string()
    .regex(/^$|^[1-9]\d*$/)
    .refine((value) => value === "" || Number(value) <= 1048576),
});

export function RAGFlowEmbedding({ providerId = "" }: { providerId?: string }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const settings = useQuery({
    queryKey: settingsKey,
    queryFn: async () =>
      unwrap(await api.GET("/admin/ai/kickoff-ragflow/embedding")),
  });
  const providers = useQuery({
    queryKey: ["admin", "ragflow-embedding-providers"],
    queryFn: async () => {
      const load = async (cursor?: string) =>
        unwrap(
          await api.GET("/admin/ai/providers", {
            params: { query: { cursor, limit: 100 } },
          }),
        );
      let page = await load();
      const items = [...page.items];
      while (page.next_cursor) {
        page = await load(page.next_cursor);
        items.push(...page.items);
      }
      return items;
    },
  });
  const form = useForm<z.infer<typeof fields>>({
    resolver: zodResolver(fields),
    defaultValues: {
      provider_id: z.uuid().safeParse(providerId).success ? providerId : "",
      model_name: "",
      max_input_tokens: "",
    },
  });
  const save = useMutation({
    mutationFn: async (data: z.infer<typeof fields>) =>
      unwrap(
        await api.PUT("/admin/ai/kickoff-ragflow/embedding", {
          params: { header: csrfHeaders() },
          body: {
            provider_id: data.provider_id,
            model_name: data.model_name,
            ...(data.max_input_tokens === ""
              ? {}
              : { max_input_tokens: Number(data.max_input_tokens) }),
          },
        }),
      ),
    onSuccess: (state) => queryClient.setQueryData(settingsKey, state),
  });
  const state = settings.data;
  const errors = form.formState.errors;
  const loading = settings.isPending || providers.isPending;
  const canConfigure =
    state && state.status !== "not_connected" && !!providers.data?.length;
  return (
    <section className="max-w-4xl overflow-hidden rounded-xl border bg-card">
      <header className="flex flex-wrap items-start justify-between gap-3 border-b px-6 py-5">
        <div className="space-y-1">
          <h2 className="font-semibold">{t("p1.ragEmbeddingTitle")}</h2>
          <p className="text-sm text-muted-foreground">
            {t("p1.ragEmbeddingHelp")}
          </p>
        </div>
        {state && (
          <Badge
            variant={state.status === "configured" ? "default" : "secondary"}
          >
            {t(`p1.ragEmbeddingStatus_${state.status}`)}
          </Badge>
        )}
      </header>
      <div className="space-y-5 px-6 py-5">
        <ErrorNotice
          error={settings.error}
          retry={() => void settings.refetch()}
        />
        <ErrorNotice
          error={providers.error}
          retry={() => void providers.refetch()}
        />
        <ErrorNotice error={save.error} />
        {loading && <Skeleton className="h-20 w-full" />}
        {state?.model_name && (
          <p aria-live="polite" className="break-all text-sm">
            <span className="text-muted-foreground">
              {t("p1.ragEmbeddingCurrent")}{" "}
            </span>
            <span className="font-medium">{state.model_name}</span>
            {state.dimensions && (
              <span className="ml-2 text-muted-foreground">
                {t("p1.ragEmbeddingDimensions", { count: state.dimensions })}
              </span>
            )}
          </p>
        )}
        {state && providers.data?.length === 0 && (
          <Button variant="outline" asChild>
            <Link to="/admin/ai/providers/new">
              {t("p1.ragEmbeddingCreateProvider")}
            </Link>
          </Button>
        )}
        {canConfigure && (
          <form
            className="space-y-5"
            onSubmit={form.handleSubmit((data) => save.mutate(data))}
          >
            <div className="grid items-start gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label className="block" htmlFor="rag-embedding-provider">
                  {t("p1.ragEmbeddingProvider")}
                </Label>
                <Controller
                  control={form.control}
                  name="provider_id"
                  render={({ field }) => (
                    <Select
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={save.isPending}
                    >
                      <SelectTrigger
                        id="rag-embedding-provider"
                        className="w-full data-[size=default]:h-10"
                        aria-invalid={!!errors.provider_id}
                        onBlur={field.onBlur}
                        ref={field.ref}
                      >
                        <SelectValue
                          placeholder={t("p1.ragEmbeddingSelectProvider")}
                        />
                      </SelectTrigger>
                      <SelectContent>
                        {providers.data?.map((provider) => (
                          <SelectItem
                            key={provider.provider_id}
                            value={provider.provider_id}
                          >
                            {provider.display_name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
                {errors.provider_id && (
                  <p role="alert" className="text-xs text-destructive">
                    {t("p1.ragEmbeddingSelectProvider")}
                  </p>
                )}
              </div>
              <Field
                label={t("p1.ragEmbeddingModel")}
                error={!!errors.model_name}
              >
                <Input
                  id="rag-embedding-model"
                  required
                  maxLength={255}
                  aria-invalid={!!errors.model_name}
                  {...form.register("model_name")}
                />
              </Field>
              <Field
                label={t("p1.ragEmbeddingTokens")}
                error={!!errors.max_input_tokens}
              >
                <Input
                  id="rag-embedding-window"
                  type="number"
                  min={1}
                  max={1048576}
                  inputMode="numeric"
                  aria-invalid={!!errors.max_input_tokens}
                  {...form.register("max_input_tokens")}
                />
              </Field>
            </div>
            <Button type="submit" disabled={save.isPending}>
              {t(
                save.isPending
                  ? "p1.ragEmbeddingSaving"
                  : "p1.ragEmbeddingSave",
              )}
            </Button>
          </form>
        )}
      </div>
    </section>
  );
}
