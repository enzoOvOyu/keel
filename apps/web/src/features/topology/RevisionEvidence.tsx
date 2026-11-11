import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { DateValue, ErrorNotice, CopyValue } from "../admin/common";
import { Choice, type SetView } from "./shared";

// Preparation reads only. A captured Revision does not establish a published Release or delivery stage.
export function RevisionEvidence({
  revision,
  set,
}: {
  revision: string;
  set: SetView;
}) {
  const { t } = useTranslation();
  const scope = useEngineering();
  const { session } = useSession();
  const [input, setInput] = useState(revision);
  const [section, setSection] = useState<"assets" | "ports" | "connections">(
    "assets",
  );
  const [cursor, setCursor] = useState<string>();
  const context = scope.data;
  const key = [
    "topology",
    "revision-evidence",
    session?.user.user_id,
    context?.tenant_id,
    context?.project_id,
    context?.deployment_id,
    context?.revision,
    revision,
  ];
  const manifest = useQuery({
    queryKey: [...key, "manifest"],
    enabled: !!revision && !!context?.project_id,
    queryFn: async ({ signal }) => {
      const m = unwrap(
        await api.GET("/cmdb/revisions/{revisionId}", {
          params: { path: { revisionId: revision } },
          signal,
        }),
      ).data;
      if (
        m.project_id !== context?.project_id ||
        (context.deployment_id && m.deployment_id !== context.deployment_id)
      )
        throw new APIError(
          "REVISION_SCOPE_MISMATCH",
          t("topo.revisionScopeMismatch"),
        );
      return m;
    },
    retry: false,
  });
  const records = useQuery({
    queryKey: [
      ...key,
      manifest.data?.cmdb_revision.snapshot_hash,
      section,
      cursor,
    ],
    enabled: !!manifest.data && !manifest.isError,
    queryFn: async ({ signal }) => {
      const result =
        section === "assets"
          ? unwrap(
              await api.GET("/cmdb/revisions/{revisionId}/assets", {
                params: {
                  path: { revisionId: revision },
                  query: { limit: 25, cursor },
                },
                signal,
              }),
            )
          : unwrap(
              await api.GET("/cmdb/revisions/{revisionId}/engineering", {
                params: {
                  path: { revisionId: revision },
                  query: { section, limit: 25, cursor },
                },
                signal,
              }),
            );
      if (
        result.cmdb_revision.snapshot_hash !==
        manifest.data?.cmdb_revision.snapshot_hash
      )
        throw new APIError("REVISION_CONFLICT");
      const items =
        "section" in result
          ? result.section === "ports"
            ? result.items.map((p) => ({
                id: p.port_id,
                name: p.name,
                detail: p.port_kind,
                fact: p.fact_state,
              }))
            : result.section === "connections"
              ? result.items.map((c) => ({
                  id: c.connection_id,
                  name: c.connection_kind,
                  detail: `${c.endpoint_a_name ?? t("topo.endpointLabelMissing")} ↔ ${c.endpoint_b_name ?? t("topo.endpointLabelMissing")}`,
                  fact: c.fact_state,
                }))
              : []
          : result.items.map((a) => ({
              id: a.asset_id,
              name: a.display_name,
              detail: a.asset_type,
              fact: a.fact_state,
            }));
      return { ...result, items };
    },
    retry: false,
  });
  return (
    <section className="space-y-4">
      <div>
        <h3 className="font-semibold">{t("topo.revisionEvidence")}</h3>
        <p className="mt-1 text-xs text-muted-foreground">
          {t("topo.revisionEvidenceHint")}
        </p>
      </div>
      <ErrorNotice
        error={scope.error}
        retry={() => {
          void scope.refetch();
        }}
      />
      {!context?.project_id ? (
        <p className="text-sm text-muted-foreground">
          {t("topo.selectProjectFirst")}
        </p>
      ) : (
        <>
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault();
              setCursor(undefined);
              set({ cmdb_revision: input.trim() });
            }}
          >
            <Label htmlFor="topology-revision">CMDB Revision</Label>
            <div className="flex gap-2">
              <Input
                id="topology-revision"
                value={input}
                onChange={(e) => setInput(e.target.value)}
                required
                pattern="[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
                className="min-w-0 font-mono text-xs"
              />
              <Button type="submit" variant="outline">
                {t("topo.readRevision")}
              </Button>
            </div>
          </form>
          <ErrorNotice
            error={manifest.error || records.error}
            retry={() => {
              if (manifest.isError) void manifest.refetch();
              else void records.refetch();
            }}
          />
          {revision && manifest.isFetching && <Skeleton className="h-16" />}
          {manifest.data && !manifest.isError && (
            <>
              <dl className="grid grid-cols-2 gap-3 rounded-md border p-3 text-xs">
                <div>
                  <dt className="text-muted-foreground">{t("topo.validAt")}</dt>
                  <dd>
                    <DateValue value={manifest.data.valid_at} />
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">{t("topo.knownAt")}</dt>
                  <dd>
                    <DateValue value={manifest.data.known_at} />
                  </dd>
                </div>
                <div className="col-span-2 min-w-0">
                  <dt className="text-muted-foreground">Snapshot hash</dt>
                  <dd className="break-all font-mono">
                    {manifest.data.cmdb_revision.snapshot_hash}
                  </dd>
                </div>
              </dl>
              <Choice
                label={t("topo.revisionSection")}
                value={section}
                options={(["assets", "ports", "connections"] as const).map(
                  (id) => ({ id, label: t("topo.section_" + id) }),
                )}
                onChange={(v) => {
                  setSection(v as typeof section);
                  setCursor(undefined);
                }}
              />
              {records.isFetching ? (
                <Skeleton className="h-32" />
              ) : (
                records.data &&
                !records.isError && (
                  <>
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{t("topo.object")}</TableHead>
                          <TableHead>{t("topo.fact")}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {records.data.items.map((item) => (
                          <TableRow key={item.id}>
                            <TableCell>
                              <span className="block font-medium">
                                {item.name}
                              </span>
                              <span className="block text-xs text-muted-foreground">
                                {item.detail}
                              </span>
                              <CopyValue value={item.id} />
                            </TableCell>
                            <TableCell>{t("topo." + item.fact)}</TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                    {!records.data.items.length && (
                      <p className="text-xs text-muted-foreground">
                        {t("topo.revisionEmpty")}
                      </p>
                    )}
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <span>
                        {t("topo.loadedPage", {
                          count: records.data.items.length,
                        })}
                      </span>
                      <div className="flex gap-2">
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={!cursor}
                          onClick={() => setCursor(undefined)}
                        >
                          {t("topo.firstPage")}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={!records.data.has_more}
                          onClick={() =>
                            setCursor(records.data.next_cursor ?? undefined)
                          }
                        >
                          {t("topo.next")}
                        </Button>
                      </div>
                    </div>
                  </>
                )
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
