import { Choice } from "../admin/Choice";
import { useEngineering } from "../project/context";
import "./retirement-i18n";
import { Textarea } from "@keel/ui/components/textarea";
import { Field } from "../admin/common";
import type { ColumnDef } from "@tanstack/react-table";
import "./asset-workbench-i18n";
import { useMemo, useRef, useState } from "react";
import { useMutation, useQueryClient, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { CatalogRows } from "./CatalogTables";
import { ErrorNotice } from "../admin/common";
import type { Asset } from "./api";
export function AssetBatchEdit({
  assets,
  onClose,
  mode = "edit",
}: {
  mode?: "edit" | "retire" | "assign";
  assets: Asset[];
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const [rows, setRows] = useState(assets);
  const [reason, setReason] = useState("");
  const retiring = mode === "retire";
  const assigning = mode === "assign";
  const engineering = useEngineering();
  const [projectId, setProjectId] = useState(
    engineering.data?.project_id || "",
  );
  const [deploymentId, setDeploymentId] = useState(
    engineering.data?.deployment_id || "",
  );
  const [validFrom] = useState(() => new Date().toISOString());
  const project = useQuery({
    queryKey: ["project", "selected", projectId],
    enabled: assigning && !!projectId,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}", {
          params: { path: { project_id: projectId } },
        }),
      ),
  });
  const deployment = useQuery({
    queryKey: ["project", "selected-deployment", projectId, deploymentId],
    enabled: assigning && !!deploymentId,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/deployments/{deployment_id}", {
          params: { path: { deployment_id: deploymentId } },
        }),
      ),
  });
  const titleKey = assigning
    ? "retirement.assignTitle"
    : retiring
      ? "retirement.batchTitle"
      : "assetWork.batchEdit";
  const confirmKey = assigning
    ? "retirement.assignConfirm"
    : retiring
      ? "retirement.confirm"
      : "cm.save";

  const [result, setResult] =
    useState<components["schemas"]["CmdbBulkResult"]>();
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const save = useMutation({
    mutationFn: async () => {
      if (assigning) {
        const body = {
          project_id: projectId,
          deployment_id: deploymentId || undefined,
          valid_from: validFrom,
          reason: reason.trim() || undefined,
          items: rows.map((a) => ({
            asset_id: a.asset_id,
            revision: a.revision,
          })),
        };
        const fingerprint = JSON.stringify(body);
        if (attempt.current?.body !== fingerprint)
          attempt.current = { body: fingerprint, key: crypto.randomUUID() };
        return unwrap(
          await api.POST("/cmdb/assets/project-assignments/bulk", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": attempt.current.key,
              },
            },
            body,
          }),
        );
      }
      if (retiring) {
        const body = {
          reason: reason.trim(),
          items: rows.map((a) => ({
            asset_id: a.asset_id,
            revision: a.revision,
          })),
        };
        const fingerprint = JSON.stringify(body);
        if (attempt.current?.body !== fingerprint)
          attempt.current = { body: fingerprint, key: crypto.randomUUID() };
        return unwrap(
          await api.POST("/cmdb/assets/retire/bulk", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": attempt.current.key,
              },
            },
            body,
          }),
        );
      }
      const body = {
        items: rows.map((a) => ({
          asset_id: a.asset_id,
          revision: a.revision,
          patch: {
            display_name: a.display_name.trim(),
            device_subtype: a.device_subtype || "",
          },
        })),
      };
      const fingerprint = JSON.stringify(body);
      if (attempt.current?.body !== fingerprint)
        attempt.current = { body: fingerprint, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/cmdb/assets/bulk-update", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": attempt.current.key,
            },
          },
          body,
        }),
      );
    },
    onSuccess: async (data) => {
      setResult(data);
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
    },
  });
  const retry = useMutation({
    mutationFn: async () => {
      const ids =
        result?.items
          .filter((i) => i.status !== "succeeded")
          .map((i) => i.item_id) || [];
      const refreshed: Asset[] = [];
      for (let offset = 0; offset < ids.length; offset += 10) {
        const group = await Promise.all(
          ids.slice(offset, offset + 10).map(
            async (id) =>
              unwrap(
                await api.GET("/cmdb/assets/{assetId}", {
                  params: { path: { assetId: id } },
                }),
              ).data,
          ),
        );
        refreshed.push(...group);
      }
      return refreshed;
    },
    onSuccess: (fresh) => {
      setRows(fresh);
      setResult(undefined);
      save.reset();
      attempt.current = undefined;
    },
  });
  const editColumns = useMemo<ColumnDef<Asset>[]>(
    () => [
      {
        id: "name",
        header: t("cm.name"),
        cell: ({ row }) => (
          <Input
            aria-label={t("cm.name") + " " + (row.index + 1)}
            value={row.original.display_name}
            disabled={save.isPending}
            onChange={(e) =>
              setRows((items) =>
                items.map((a, i) =>
                  i === row.index ? { ...a, display_name: e.target.value } : a,
                ),
              )
            }
          />
        ),
      },
      {
        id: "subtype",
        header: t("assetWork.subtype"),
        cell: ({ row }) => (
          <Input
            aria-label={t("assetWork.subtype") + " " + (row.index + 1)}
            value={row.original.device_subtype || ""}
            disabled={save.isPending}
            onChange={(e) =>
              setRows((items) =>
                items.map((a, i) =>
                  i === row.index
                    ? { ...a, device_subtype: e.target.value }
                    : a,
                ),
              )
            }
          />
        ),
      },
    ],
    [t, save.isPending],
  );
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending && !retry.isPending) onClose();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>{t(titleKey)}</SheetTitle>
          <SheetDescription>
            {t(
              assigning
                ? "retirement.assignHelp"
                : retiring
                  ? "retirement.help"
                  : "assetWork.batchHelp",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 p-6">
          <ErrorNotice
            error={
              save.error || retry.error || project.error || deployment.error
            }
          />
          {result ? (
            <>
              <p role="status">
                {t("bulk.result", {
                  success: result.succeeded_count,
                  failed: result.failed_count,
                })}
              </p>
              <CatalogRows
                items={result.items}
                columns={[
                  {
                    id: "name",
                    header: t("cm.name"),
                    cell: ({ row }) =>
                      rows.find((a) => a.asset_id === row.original.item_id)
                        ?.display_name || t("cm.unknown"),
                  },
                  {
                    id: "status",
                    header: t("bulk.status"),
                    cell: ({ row }) =>
                      row.original.status === "succeeded"
                        ? t("assetWork.saved")
                        : row.original.message,
                  },
                ]}
              />
              {result.failed_count > 0 && (
                <Button
                  variant="outline"
                  disabled={retry.isPending}
                  onClick={() => retry.mutate()}
                >
                  {t("assetWork.refreshFailed")}
                </Button>
              )}
            </>
          ) : (
            <div className="space-y-5">
              {assigning && (
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field label={t("p2.selectProject")}>
                    <Choice
                      kind="projects"
                      value={projectId}
                      label={project.data?.name || t("p2.selectProject")}
                      disabled={save.isPending}
                      onChange={(id) => {
                        setProjectId(id);
                        setDeploymentId("");
                      }}
                    />
                  </Field>
                  <Field label={t("p2.selectDeployment")}>
                    <Choice
                      kind="deployments"
                      project={projectId}
                      value={deploymentId}
                      label={deployment.data?.name || t("p2.selectDeployment")}
                      disabled={save.isPending || !projectId}
                      onChange={setDeploymentId}
                    />
                    {deploymentId && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={save.isPending}
                        onClick={() => setDeploymentId("")}
                      >
                        {t("retirement.projectOnly")}
                      </Button>
                    )}
                  </Field>
                </div>
              )}
              {(retiring || assigning) && (
                <Field
                  label={t(
                    assigning ? "retirement.assignReason" : "retirement.reason",
                  )}
                >
                  <Textarea
                    value={reason}
                    disabled={save.isPending}
                    onChange={(e) => setReason(e.target.value)}
                  />
                </Field>
              )}
              <CatalogRows
                items={rows}
                columns={
                  mode !== "edit"
                    ? [
                        {
                          id: "name",
                          header: t("cm.name"),
                          cell: ({ row }) => row.original.display_name,
                        },
                        {
                          id: "lifecycle",
                          header: t("cm.lifecycle"),
                          cell: ({ row }) =>
                            t("cm." + row.original.lifecycle_state),
                        },
                      ]
                    : editColumns
                }
              />
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              disabled={save.isPending || retry.isPending}
              onClick={onClose}
            >
              {t("cm.close", { defaultValue: t("cm.cancel") })}
            </Button>
            {!result && (
              <Button
                disabled={
                  save.isPending ||
                  (assigning
                    ? !projectId ||
                      project.isPending ||
                      !!project.error ||
                      (!!deploymentId &&
                        (deployment.isPending || !!deployment.error))
                    : retiring
                      ? !reason.trim()
                      : rows.some((a) => !a.display_name.trim()))
                }
                variant={retiring ? "destructive" : "default"}
                onClick={() => save.mutate()}
              >
                {t(confirmKey)}
              </Button>
            )}
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
