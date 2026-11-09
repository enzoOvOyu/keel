import { useRef } from "react";
import { useForm } from "react-hook-form";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Field, ErrorNotice } from "../admin/common";
import { assetTypes } from "./api";
const schema = z.object({
  display_name: z.string().trim().min(1),
  asset_type: z.string().min(1),
  evidence: z.string().trim().min(1),
});
type Values = z.infer<typeof schema>;
type Create = components["schemas"]["CmdbAssetCreate"];
export function AssetForm({
  project,
  deployment,
  open,
  onClose,
  onCreated,
}: {
  project: string;
  deployment?: string | null;
  open: boolean;
  onClose: () => void;
  onCreated: (id: string) => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { display_name: "", asset_type: "server", evidence: "" },
  });
  const attempt = useRef<
    | {
        fingerprint: string;
        createKey: string;
        assignKey: string;
        body: Create;
        id?: string;
        validFrom: string;
      }
    | undefined
  >(undefined);
  const policy = useQuery({
    queryKey: ["cmdb", "authority-policy"],
    queryFn: async () => unwrap(await api.GET("/cmdb/authority-policy")),
    retry: false,
  });
  const save = useMutation({
    mutationFn: async (values: Values) => {
      if (!policy.data) throw Error("Authority policy unavailable");
      const fingerprint = JSON.stringify(values);
      if (
        !attempt.current ||
        (attempt.current.fingerprint !== fingerprint && !attempt.current.id)
      ) {
        const now = new Date().toISOString();
        const createKey = crypto.randomUUID();
        attempt.current = {
          fingerprint,
          createKey,
          assignKey: crypto.randomUUID(),
          validFrom: now,
          body: {
            display_name: values.display_name,
            asset_type: values.asset_type,
            fact_state: "planned",
            provenance: [
              {
                source_system: "manual",
                source_revision_id: createKey,
                evidence_ref: values.evidence,
                observed_at: now,
                received_at: now,
                authority_policy_revision:
                  policy.data.authority_policy_revision,
              },
            ],
          },
        };
      }
      const current = attempt.current;
      if (!current.id) {
        const created = unwrap(
          await api.POST("/cmdb/assets", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": current.createKey,
              },
            },
            body: current.body,
          }),
        );
        current.id = created.data.ci_id;
      }
      unwrap(
        await api.POST("/cmdb/ci/{ciId}/project-assignments", {
          params: {
            path: { ciId: current.id },
            header: { ...csrfHeaders(), "Idempotency-Key": current.assignKey },
          },
          body: {
            project_id: project,
            ...(deployment ? { deployment_id: deployment } : {}),
            valid_from: current.validFrom,
          },
        }),
      );
      return current.id;
    },
    onSuccess: async (id) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      toast.success(t("cm.created"));
      onCreated(id);
    },
  });
  return (
    <Sheet
      open={open}
      onOpenChange={(v) => {
        if (!v && !save.isPending) onClose();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{t("cm.create")}</SheetTitle>
          <SheetDescription>{t("cm.createHelp")}</SheetDescription>
        </SheetHeader>
        <form
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
          className="space-y-6 p-6"
        >
          <ErrorNotice
            error={policy.error || save.error}
            retry={policy.isError ? () => void policy.refetch() : undefined}
          />
          {save.isError && attempt.current?.id && (
            <p role="status" className="text-sm text-warning">
              {t("cm.retryAssign")}
            </p>
          )}
          <fieldset
            disabled={save.isPending || !!attempt.current?.id}
            className="space-y-5"
          >
            <Field
              label={t("cm.name")}
              error={!!form.formState.errors.display_name}
            >
              <Input autoFocus {...form.register("display_name")} />
            </Field>
            <Field label={t("cm.type")}>
              <Select
                value={form.watch("asset_type")}
                onValueChange={(v) =>
                  form.setValue("asset_type", v, { shouldDirty: true })
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {assetTypes.map((v) => (
                    <SelectItem key={v} value={v}>
                      {t("cm." + v)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field
              label={t("cm.evidence")}
              help={t("cm.evidenceHelp")}
              error={!!form.formState.errors.evidence}
            >
              <Textarea rows={4} {...form.register("evidence")} />
            </Field>
          </fieldset>
          <div className="flex justify-end gap-2 border-t pt-5">
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              disabled={save.isPending}
            >
              {t("cm.cancel")}
            </Button>
            <Button disabled={save.isPending || !policy.data}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t(
                save.isPending
                  ? "cm.creating"
                  : attempt.current?.id
                    ? "cm.associate"
                    : "cm.create",
              )}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
