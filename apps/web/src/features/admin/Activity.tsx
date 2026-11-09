import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Collection, useList, DateValue, Status, CopyValue } from "./common";
export function Activity({ logs = false }: { logs?: boolean }) {
  const { t } = useTranslation();
  const filter = useList();
  const [event, setEvent] = useState<components["schemas"]["AuditEvent"]>();
  const audit = useQuery({
    queryKey: ["admin", "audit", filter.q, filter.cursor],
    enabled: !logs,
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/audit-events", {
          params: { query: { q: filter.q, cursor: filter.cursor } },
        }),
      ),
  });
  const logQuery = useQuery({
    queryKey: ["admin", "logs", filter.q, filter.cursor],
    enabled: logs,
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/platform-logs", {
          params: { query: { q: filter.q, cursor: filter.cursor } },
        }),
      ),
    retry: false,
  });
  return (
    <>
      <PageHeader
        title={t(logs ? "p1.logs" : "p1.audit")}
        description={t(logs ? "p1.logsHelp" : "p1.auditHelp")}
      />
      {logs ? (
        <Collection
          query={logQuery}
          filter={filter}
          columns={[
            {
              header: t("p1.time"),
              cell: ({ row }) => <DateValue value={row.original.timestamp} />,
            },
            { header: t("p1.severity"), accessorKey: "severity" },
            {
              header: t("p1.message"),
              cell: ({ row }) => (
                <p className="max-w-2xl break-words">{row.original.message}</p>
              ),
            },
            {
              header: t("p1.requestId"),
              cell: ({ row }) =>
                row.original.request_id ? (
                  <span className="flex items-center gap-2">
                    <code className="max-w-40 truncate text-xs">
                      {row.original.request_id}
                    </code>
                    <CopyValue value={row.original.request_id} />
                  </span>
                ) : (
                  "—"
                ),
            },
          ]}
        />
      ) : (
        <Collection
          query={audit}
          filter={filter}
          columns={[
            {
              header: t("p1.time"),
              cell: ({ row }) => <DateValue value={row.original.occurred_at} />,
            },
            {
              header: t("p1.action"),
              cell: ({ row }) => (
                <Button
                  variant="link"
                  className="h-auto p-0 text-foreground"
                  onClick={() => setEvent(row.original)}
                >
                  {row.original.action}
                </Button>
              ),
            },
            {
              header: t("p1.user"),
              cell: ({ row }) => row.original.actor_name || "—",
            },
            {
              header: t("p1.target"),
              cell: ({ row }) =>
                row.original.target_name || row.original.target_type,
            },
            {
              header: t("p1.scope"),
              cell: ({ row }) =>
                t("p1." + row.original.scope, {
                  defaultValue: row.original.scope,
                }),
            },
            {
              header: t("p1.outcome"),
              cell: ({ row }) => <Status value={row.original.outcome} />,
            },
          ]}
        />
      )}
      <Sheet
        open={!!event}
        onOpenChange={(v) => {
          if (!v) setEvent(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{event?.action}</SheetTitle>
            <SheetDescription>{t("p1.auditHelp")}</SheetDescription>
          </SheetHeader>
          {event && (
            <div className="space-y-6 px-6 pb-8 text-sm">
              <div className="flex justify-between">
                <Status value={event.outcome} />
                <DateValue value={event.occurred_at} />
              </div>
              <dl className="space-y-4">
                <div>
                  <dt className="text-muted-foreground">{t("p1.target")}</dt>
                  <dd className="mt-1">
                    {event.target_name || event.target_type}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">{t("p1.message")}</dt>
                  <dd className="mt-1">{event.reason || "—"}</dd>
                </div>
              </dl>
              <details className="border-t pt-4">
                <summary>{t("p1.technical")}</summary>
                <dl className="mt-4 space-y-3 break-all text-xs">
                  {[
                    ["event_id", event.event_id],
                    ["actor_user_id", event.actor_user_id],
                    ["target_id", event.target_id],
                    ["request_id", event.request_id],
                  ].map(([key, value]) => (
                    <div key={key}>
                      <dt className="text-muted-foreground">{key}</dt>
                      <dd>
                        <code>{value || "—"}</code>
                        {value && <CopyValue value={value} />}
                      </dd>
                    </div>
                  ))}
                </dl>
              </details>
              {Object.keys(event.before_summary).length +
                Object.keys(event.after_summary).length >
                0 && (
                <div className="grid gap-4">
                  <pre className="overflow-auto rounded-lg bg-muted p-4 text-xs">
                    {JSON.stringify(event.before_summary, null, 2)}
                  </pre>
                  <pre className="overflow-auto rounded-lg bg-muted p-4 text-xs">
                    {JSON.stringify(event.after_summary, null, 2)}
                  </pre>
                </div>
              )}
            </div>
          )}
        </SheetContent>
      </Sheet>
    </>
  );
}
