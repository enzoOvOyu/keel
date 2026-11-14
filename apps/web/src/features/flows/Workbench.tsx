import { FlowErrorNotice as ErrorNotice } from "./Notice";
import "./workbenchI18n";
import { lazy, Suspense, useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  GitBranch,
  Plus,
  Search,
  ArrowLeft,
  Play,
  CheckCircle2,
  FileCode2,
} from "lucide-react";
import { api, unwrap, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  Navigate,
  projectFromURL,
  useLocation,
  useNavigate,
  useSearchParams,
} from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Collection, Field } from "../admin/common";
import { useEngineering } from "../project/context";
import { flowDocument, flowLabels } from "./document";
import { FileRevisionPicker, type SelectedFile } from "./Library";
const Studio = lazy(() =>
  import("./Studio").then((m) => ({ default: m.Studio })),
);
const Library = lazy(() =>
  import("./Library").then((m) => ({ default: m.FlowLibrary })),
);
const Center = lazy(() =>
  import("./ExecutionCenter").then((m) => ({ default: m.ExecutionCenter })),
);
export type WBContext = components["schemas"]["WorkbenchWorkbenchContext"];
export type SourceDocument = components["schemas"]["WorkbenchSourceDocument"];
export type WorkbenchProps = {
  context: WBContext;
  can: (permission: string) => boolean;
};
export function KeelWorkbench() {
  const engineering = useEngineering();
  const project = projectFromURL();
  const { pathname } = useLocation();
  const { t } = useTranslation();
  const runtime = useQuery({
    queryKey: ["flows-wb", project, "context", engineering.data?.permissions],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/context", {
          signal,
          params: { header: { "X-Project-ID": project! } },
        }),
      ),
    enabled: !!engineering.data?.permissions.includes("flows.read"),
    retry: false,
    staleTime: 60000,
  });
  if (engineering.data && !engineering.data.permissions.includes("flows.read"))
    return <p role="alert">{t("flows.denied")}</p>;
  if (engineering.isPending || (runtime.isPending && !runtime.error))
    return <Skeleton className="h-[70vh]" />;
  if (engineering.error || runtime.error)
    return (
      <ErrorNotice
        error={engineering.error || runtime.error}
        retry={() => void runtime.refetch()}
      />
    );
  if (!runtime.data) return <p role="alert">{t("flows.denied")}</p>;
  const context = runtime.data;
  const props = {
    context,
    can: (p: string) => context.permissions.includes(p),
  };
  if (pathname.startsWith("/flows/workbench")) {
    const execution = pathname.match(/\/executions\/([^/]+)/)?.[1];
    const flow = pathname.match(/\/flows\/edit\/[^/]+\/([^/]+)/)?.[1];
    return (
      <Navigate
        to={
          execution
            ? "/flows/runs/" + execution
            : flow
              ? "/flows/studio/" + flow
              : "/flows/studio"
        }
        replace
      />
    );
  }
  const id = pathname.match(/^\/flows\/studio\/([^/]+)$/)?.[1];
  return (
    <div
      className="mx-auto min-w-0 max-w-[1920px]"
      data-testid="keel-flows-workbench"
    >
      <Suspense fallback={<Skeleton className="h-[70vh]" />}>
        {pathname.startsWith("/flows/library") ? (
          <Library key={project} {...props} />
        ) : pathname.startsWith("/flows/runs") ? (
          <Center {...props} />
        ) : id ? (
          <Studio key={project + id} id={decodeURIComponent(id)} {...props} />
        ) : (
          <FlowCatalog {...props} />
        )}
      </Suspense>
    </div>
  );
}
export function WBHeader({
  title,
  children,
  back,
}: {
  title: string;
  children?: React.ReactNode;
  back?: string;
}) {
  const { t } = useTranslation();
  return (
    <header className="mb-5 flex flex-wrap items-center justify-between gap-3">
      <div className="flex min-w-0 items-center gap-3">
        {back ? (
          <Button variant="ghost" size="icon" asChild aria-label={t("wb.back")}>
            <Link to={back}>
              <ArrowLeft className="size-4" />
            </Link>
          </Button>
        ) : (
          <span className="rounded-lg border bg-surface p-2">
            <GitBranch className="size-5 text-primary" />
          </span>
        )}
        <div>
          <div className="text-xs text-muted-foreground">Flows</div>
          <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">{children}</div>
    </header>
  );
}
function FlowCatalog({ context, can }: WorkbenchProps) {
  const { t } = useTranslation();
  const project = projectFromURL();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") || "");
  const cursor = params.get("cursor") || undefined;
  const query = useQuery({
    queryKey: ["flows-wb", project, "flows", params.get("q"), cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/flows", {
          signal,
          params: {
            header: { "X-Project-ID": project! },
            query: { limit: 40, q: params.get("q") || undefined, cursor },
          },
        }),
      ),
  });
  return (
    <>
      <WBHeader title={t("wb.studio")}>
        <Badge variant="outline">Kestra {context.runtime_version}</Badge>
        {can("flows.manage") && (
          <Button asChild>
            <Link to="/flows/studio/new">
              <Plus className="size-4" />
              {t("wb.create")}
            </Link>
          </Button>
        )}
      </WBHeader>
      <form
        className="mb-4 flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setParams({ q: search });
        }}
      >
        <div className="relative w-full max-w-md">
          <Search className="absolute left-3 top-3 size-4 text-muted-foreground" />
          <Input
            className="pl-9"
            placeholder={t("wb.search")}
            aria-label={t("wb.search")}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <Button variant="outline">{t("p1.searchAction")}</Button>
      </form>
      <Collection
        query={query}
        columns={[
          {
            accessorKey: "flow_id",
            header: t("wb.name"),
            cell: ({ row }) => (
              <Link
                to={"/flows/studio/" + encodeURIComponent(row.original.flow_id)}
                className="flex items-center gap-3 py-1 font-medium text-foreground hover:text-primary"
              >
                <FileCode2 className="size-4 text-primary" />
                <span>
                  {row.original.flow_id}
                  <span className="mt-1 block text-xs font-normal text-muted-foreground">
                    {row.original.description}
                  </span>
                </span>
              </Link>
            ),
          },
          {
            accessorKey: "revision",
            header: t("wb.revision"),
            cell: ({ row }) => (
              <Badge variant="outline">r{row.original.revision}</Badge>
            ),
          },
          {
            accessorKey: "disabled",
            header: t("wb.status"),
            cell: ({ row }) => (
              <span className="flex items-center gap-1.5 text-xs">
                <CheckCircle2 className="size-3 text-muted-foreground" />
                {t(row.original.disabled ? "p1.disabled" : "p1.enabled")}
              </span>
            ),
          },
          {
            id: "open",
            header: "",
            cell: ({ row }) => (
              <Button variant="ghost" size="sm" asChild>
                <Link
                  to={
                    "/flows/studio/" + encodeURIComponent(row.original.flow_id)
                  }
                >
                  {t("wb.open")}
                </Link>
              </Button>
            ),
          },
        ]}
        emptyAction={
          can("flows.manage") ? (
            <Button asChild>
              <Link to="/flows/studio/new">{t("wb.create")}</Link>
            </Button>
          ) : null
        }
      />
      <div className="mt-4 flex justify-end gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={!cursor}
          onClick={() =>
            setParams((p) => {
              p.delete("cursor");
              return p;
            })
          }
        >
          {t("p1.first")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={!query.data?.has_more || query.isFetching}
          onClick={() =>
            setParams((p) => {
              p.set("cursor", query.data!.next_cursor!);
              return p;
            })
          }
        >
          {t("wb.next")}
        </Button>
      </div>
    </>
  );
}
export function RunDialog({
  source,
  context,
  open,
  onClose,
  draftPending = false,
}: {
  source: SourceDocument;
  draftPending?: boolean;
  context: WBContext;
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const project = projectFromURL();
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [error, setError] = useState<unknown>();
  const [key, setKey] = useState(() => crypto.randomUUID());
  const [fileInput, setFileInput] = useState<string>();
  const [fileRefs, setFileRefs] = useState<Record<string, SelectedFile>>({});
  const [request, setRequest] = useState<string>();
  const document = flowDocument(source.source);
  const inputs = (document.doc.toJS()?.inputs || []) as {
    id: string;
    type: string;
    required?: boolean;
    defaults?: unknown;
    description?: string;
    values?: string[];
  }[];
  const launch = useMutation({
    mutationFn: async () => {
      const body: Record<string, unknown> = {};
      for (const input of inputs) {
        const value = values[input.id] ?? input.defaults;
        if (value === undefined || value === "") continue;
        if (
          ["JSON", "ARRAY", "OBJECT"].includes(input.type) &&
          typeof value === "string"
        )
          body[input.id] = JSON.parse(value);
        else if (["INT", "FLOAT", "NUMBER"].includes(input.type))
          body[input.id] = Number(value);
        else body[input.id] = value;
      }
      return unwrap(
        await api.POST("/flows/workbench/executions", {
          params: {
            header: {
              "X-Project-ID": project!,
              "Idempotency-Key": key,
              "X-CSRF-Token": "",
            },
          },
          body: {
            flow_id: source.flow_id,
            flow_revision: source.revision!,
            inputs: body,
            input_files: Object.entries(fileRefs).map(([input_id, file]) => ({
              input_id,
              file_ref: file.file_ref,
            })),
          },
        }),
      );
    },
    onSuccess: (v) => {
      if (v.dispatch_state === "failed") {
        setKey(crypto.randomUUID());
        setRequest(undefined);
        setError(new APIError("EXECUTION_INPUT_FAILED", v.message || ""));
        return;
      }
      setRequest(v.request_id);
      if (v.execution_id && projectFromURL() === project) {
        onClose();
        navigate("/flows/runs/" + v.execution_id);
      }
    },
    onError: setError,
  });
  const receipt = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.GET("/flows/workbench/launches/{request_id}", {
          params: {
            header: { "X-Project-ID": project! },
            path: { request_id: request! },
          },
        }),
      ),
    onSuccess: (v) => {
      if (v.execution_id && projectFromURL() === project) {
        onClose();
        navigate("/flows/runs/" + v.execution_id);
      }
    },
  });
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
    >
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {t("wb.run")} · {source.flow_id}
          </DialogTitle>
          <DialogDescription>
            {t("wb.revision")} {source.revision} · {context.namespace}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setError(undefined);
            launch.mutate();
          }}
          className="space-y-4"
        >
          <ErrorNotice error={error || receipt.error} />
          {draftPending && (
            <p className="rounded-md bg-muted px-3 py-2 text-sm">
              {t("wb.runSavedNotice", { revision: source.revision })}
            </p>
          )}
          {inputs
            .filter(
              (i) =>
                i.type !== "FILE" ||
                !flowLabels(document.doc.toJS()?.labels).some(
                  (l) => l.key === "keel.script." + i.id,
                ),
            )
            .map((input) => (
              <Field
                key={input.id}
                label={input.id + (input.required ? " *" : "")}
                help={input.description}
              >
                {input.type === "FILE" ? (
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setFileInput(input.id)}
                  >
                    {fileRefs[input.id]
                      ? fileRefs[input.id].path +
                        " · r" +
                        fileRefs[input.id].revision
                      : t("wb.chooseFile")}
                  </Button>
                ) : ["BOOL", "BOOLEAN"].includes(input.type) ? (
                  <Checkbox
                    aria-label={input.id}
                    checked={Boolean(values[input.id] ?? input.defaults)}
                    onCheckedChange={(v) =>
                      setValues({ ...values, [input.id]: v === true })
                    }
                  />
                ) : ["JSON", "ARRAY", "OBJECT"].includes(input.type) ? (
                  <Textarea
                    value={String(
                      values[input.id] ??
                        (input.defaults
                          ? JSON.stringify(input.defaults, null, 2)
                          : ""),
                    )}
                    onChange={(e) =>
                      setValues({ ...values, [input.id]: e.target.value })
                    }
                  />
                ) : (
                  <Input
                    required={input.required}
                    type={
                      input.type === "SECRET"
                        ? "password"
                        : ["INT", "FLOAT", "NUMBER"].includes(input.type)
                          ? "number"
                          : "text"
                    }
                    value={String(values[input.id] ?? input.defaults ?? "")}
                    onChange={(e) =>
                      setValues({ ...values, [input.id]: e.target.value })
                    }
                  />
                )}
              </Field>
            ))}
          {request && !launch.data?.execution_id && (
            <div className="rounded-lg border p-3 text-sm">
              <p>{t("wb.uncertain")}</p>
              <Button
                className="mt-2"
                type="button"
                variant="outline"
                onClick={() => receipt.mutate()}
                disabled={receipt.isPending}
              >
                {t("wb.checkReceipt")}
              </Button>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" type="button" onClick={onClose}>
              {t("wb.cancel")}
            </Button>
            <Button type="submit" disabled={launch.isPending || !!request}>
              <Play className="size-4" />
              {t("wb.confirmRun")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
      <FileRevisionPicker
        open={!!fileInput}
        onClose={() => setFileInput(undefined)}
        onPick={(file) => {
          if (fileInput) setFileRefs((v) => ({ ...v, [fileInput]: file }));
        }}
      />
    </Dialog>
  );
}
