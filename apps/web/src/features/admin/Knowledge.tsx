import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  FileText,
  Upload,
  Layers,
  Check,
  ArrowRight,
  Loader2,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { useCan } from "../auth/session";
import { ErrorNotice, Field, DateValue } from "./common";
import { RAGFlowDiagnostics } from "./RAGFlowDiagnostics";
type Source = components["schemas"]["KickoffKnowledgeSource"];
const labels: Record<string, [string, string]> = {
  uploaded: ["待扫描", "Awaiting scan"],
  scan_pending: ["扫描排队", "Scan queued"],
  extracting: ["提取中", "Extracting"],
  pending_review: ["待人工审核", "Needs review"],
  approved: ["已批准", "Approved"],
  withdrawn: ["已撤回", "Withdrawn"],
  superseded: ["已有新版本", "Superseded"],
  rejected: ["已拒绝", "Rejected"],
  quarantined: ["已隔离", "Quarantined"],
  scan_failed: ["扫描失败", "Scan failed"],
  extraction_failed: ["提取失败", "Extraction failed"],
  building: ["构建中", "Building"],
  regressing: ["检索验证中", "Testing retrieval"],
  passed: ["验证通过", "Passed"],
  failed: ["验证失败", "Failed"],
};
export function KnowledgeSources() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const tr = (a: string, b: string) => (zh ? a : b);
  const can = useCan();
  const manage = can("platform.ai.knowledge.manage"),
    publish = can("platform.ai.knowledge.publish");
  const qc = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const [selected, setSelected] = useState<string>();
  const [upload, setUpload] = useState(false);
  const [replacement, setReplacement] = useState<Source>();
  const [reason, setReason] = useState("");
  const [chunkCursor, setChunkCursor] = useState<string>();
  const [members, setMembers] = useState<string[]>([]);
  const [packName, setPackName] = useState("");
  const list = useQuery({
    queryKey: ["knowledge", "sources", cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/knowledge-sources", {
          params: { query: { limit: 30, cursor } },
        }),
      ),
    refetchInterval: 5000,
  });
  const detail = useQuery({
    queryKey: ["knowledge", "source", selected],
    enabled: !!selected,
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/knowledge-sources/{source_id}", {
          params: { path: { source_id: selected! } },
        }),
      ),
    refetchInterval: 5000,
  });
  const chunks = useQuery({
    queryKey: [
      "knowledge",
      "chunks",
      selected,
      chunkCursor,
      detail.data?.state,
    ],
    enabled: !!selected && !!detail.data,
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/knowledge-sources/{source_id}/chunks", {
          params: {
            path: { source_id: selected! },
            query: {
              limit: 5,
              cursor: chunkCursor,
              source_revision_id: detail.data!.source_revision_id,
            },
          },
        }),
      ),
    refetchInterval: detail.data?.state === "extracting" ? 3000 : false,
  });
  const [packCursor, setPackCursor] = useState<string>();
  const packs = useQuery({
    queryKey: ["knowledge", "packs", packCursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/knowledge-packs", {
          params: { query: { limit: 10, cursor: packCursor } },
        }),
      ),
    refetchInterval: 5000,
  });
  const active = useQuery({
    queryKey: ["knowledge", "active"],
    queryFn: async () => {
      const r = await api.GET("/admin/ai/knowledge-packs/active");
      if (r.response.status === 404) return null;
      return unwrap(r);
    },
    refetchInterval: 5000,
  });
  const mutate = useMutation({
    mutationFn: async (fn: () => Promise<unknown>) => fn(),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["knowledge"] });
      setReason("");
    },
  });
  const command = (action: "ingest" | "approve" | "reject" | "withdraw") => {
    const s = detail.data;
    if (!s) return;
    mutate.mutate(async () =>
      unwrap(
        await api.POST(`/admin/ai/knowledge-sources/{source_id}/${action}`, {
          params: {
            path: { source_id: s.source_id },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: { expected_revision: s.revision, reason },
        }),
      ),
    );
  };
  const status = (state: string) => (
    <Badge
      variant={
        state === "approved" || state === "passed" ? "default" : "secondary"
      }
    >
      {labels[state]?.[zh ? 0 : 1] ?? state}
    </Badge>
  );
  const item = detail.data;
  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="max-w-2xl">
          <h2 className="text-lg font-semibold">
            {tr("可追溯的工程知识", "Engineering knowledge with provenance")}
          </h2>
          <p className="mt-2 text-sm leading-6 text-muted-foreground">
            {tr(
              "上传官方资料，扫描并审核原文后发布知识包。项目资料按项目管理。",
              "Upload official references, scan and review their contents, then publish a knowledge pack. Project evidence is managed within the project.",
            )}
          </p>
        </div>
        {manage && (
          <Button
            onClick={() => {
              setReplacement(undefined);
              setUpload(true);
            }}
          >
            <Upload />
            {tr("上传官方资料", "Upload reference")}
          </Button>
        )}
      </div>
      {manage && <RAGFlowDiagnostics />}
      {mutate.isError && <ErrorNotice error={mutate.error} />}
      <div className="grid items-start gap-8 xl:grid-cols-[minmax(0,1fr)_340px]">
        <section className="min-w-0">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold">
              {tr("知识来源", "Reference library")}
            </h3>
            <span className="text-xs text-muted-foreground">
              PDF · Markdown · TXT
            </span>
          </div>
          {list.isPending ? (
            <Skeleton className="h-60" />
          ) : list.isError ? (
            <ErrorNotice error={list.error} retry={() => void list.refetch()} />
          ) : (
            <div className="divide-y rounded-xl border bg-card">
              {!list.data?.items.length && (
                <div className="px-6 py-12 text-center">
                  <FileText className="mx-auto mb-3 size-7 text-muted-foreground" />
                  <p className="font-medium">
                    {tr(
                      "从一份官方资料开始",
                      "Start with an official reference",
                    )}
                  </p>
                  <p className="mt-2 text-sm text-muted-foreground">
                    {tr(
                      "硬件手册、端口规范和机柜部署指南均可成为待审核来源。",
                      "Hardware manuals, port specifications and rack deployment guides can be reviewed here.",
                    )}
                  </p>
                </div>
              )}
              {list.data?.items.map((s) => (
                <div
                  key={s.source_id}
                  className="flex items-center gap-3 px-4 py-4"
                >
                  {manage && (
                    <Checkbox
                      aria-label={
                        tr("加入知识包：", "Include in pack: ") + s.title
                      }
                      disabled={s.state !== "approved"}
                      checked={members.includes(s.source_revision_id)}
                      onCheckedChange={(v) =>
                        setMembers(
                          v
                            ? [...members, s.source_revision_id]
                            : members.filter((x) => x !== s.source_revision_id),
                        )
                      }
                    />
                  )}
                  <button
                    className="group min-w-0 flex-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-sm"
                    onClick={() => {
                      setSelected(s.source_id);
                      setChunkCursor(undefined);
                      setReason("");
                    }}
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium group-hover:text-primary">
                        {s.title}
                      </span>
                      {status(s.state)}
                    </div>
                    <p className="mt-1 truncate text-sm text-muted-foreground">
                      {s.publisher} · {s.document_version}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {s.applicability}
                    </p>
                  </button>
                  <ArrowRight className="size-4 shrink-0 text-muted-foreground" />
                </div>
              ))}
            </div>
          )}
          <div className="mt-3 flex gap-2">
            {cursor && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setCursor(undefined)}
              >
                {tr("回到首页", "First page")}
              </Button>
            )}
            {list.data?.has_more && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setCursor(list.data!.next_cursor!)}
              >
                {tr("下一页", "Next page")}
              </Button>
            )}
          </div>
        </section>
        <aside className="space-y-5">
          <div className="rounded-xl border p-5">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <Layers className="size-4" />
              {tr("当前知识包", "Active knowledge pack")}
            </div>
            {active.isError ? (
              <ErrorNotice error={active.error} />
            ) : active.isPending ? (
              <Skeleton className="mt-4 h-12" />
            ) : active.data ? (
              <>
                <p className="mt-3 font-medium">{active.data.display_name}</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  {active.data.source_revision_ids.length}{" "}
                  {tr(
                    "份已批准来源 · 新任务将固定此版本",
                    "approved references · pinned by new imports",
                  )}
                </p>
              </>
            ) : (
              <p className="mt-3 text-sm leading-6 text-muted-foreground">
                {tr(
                  "尚未激活。确定性解析仍可使用，厂商知识推断暂不可用。",
                  "None active. Deterministic parsing remains available; vendor knowledge inference is unavailable.",
                )}
              </p>
            )}
          </div>
          {manage && (
            <form
              className="space-y-3 rounded-xl border p-5"
              onSubmit={(e) => {
                e.preventDefault();
                mutate.mutate(async () => {
                  await unwrap(
                    await api.POST("/admin/ai/knowledge-packs", {
                      params: {
                        header: {
                          ...csrfHeaders(),
                          "Idempotency-Key": crypto.randomUUID(),
                        },
                      },
                      body: {
                        display_name: packName,
                        source_revision_ids: members,
                        canonical_schema_version: "1.0.0",
                        rule_revision_ids: ["kickoff-normalize-v1"],
                        mapping_revision_ids: [],
                        retrieval_config_revision: "fts-trgm-v1",
                        regression_dataset_revision: "kickoff-reference-v1",
                      },
                    }),
                  );
                  setPackName("");
                  setMembers([]);
                });
              }}
            >
              <h3 className="text-sm font-semibold">
                {tr("构建新版本", "Build a revision")}
              </h3>
              <p className="text-xs leading-5 text-muted-foreground">
                {tr(
                  "勾选已批准来源。检索回归通过后才能激活；构建不会覆盖当前版本。",
                  "Select approved references. Retrieval regression must pass before activation; building preserves the active version.",
                )}
              </p>
              <Input
                aria-label={tr("知识包名称", "Pack name")}
                placeholder={tr(
                  "例如：GPU 机房实施基线",
                  "e.g. GPU deployment baseline",
                )}
                required
                value={packName}
                onChange={(e) => setPackName(e.target.value)}
              />
              <Button
                variant="secondary"
                className="w-full"
                disabled={!members.length || mutate.isPending}
              >
                {tr("构建知识包", "Build pack")} · {members.length}
              </Button>
            </form>
          )}
        </aside>
      </div>
      <section>
        <h3 className="mb-3 text-sm font-semibold">
          {tr("知识包版本", "Pack revisions")}
        </h3>
        {packs.isError ? (
          <ErrorNotice error={packs.error} />
        ) : packs.isPending ? (
          <Skeleton className="h-20" />
        ) : !packs.data?.items.length ? (
          <p className="text-sm text-muted-foreground">
            {tr(
              "审核资料后即可创建首个版本。",
              "Review references to create the first revision.",
            )}
          </p>
        ) : (
          <div className="divide-y rounded-xl border">
            {packs.data.items.map((p) => (
              <div key={p.revision_id} className="px-4 py-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <span className="mr-2 font-medium">{p.display_name}</span>
                    {status(p.state)}
                    {active.data?.revision_id === p.revision_id && (
                      <Badge className="ml-2" variant="outline">
                        <Check className="mr-1 size-3" />
                        {tr("使用中", "Active")}
                      </Badge>
                    )}
                    <p className="mt-1 text-xs text-muted-foreground">
                      <DateValue value={p.created_at} /> ·{" "}
                      {p.source_revision_ids.length}{" "}
                      {tr("份来源", "references")}
                    </p>
                  </div>
                  {publish &&
                    p.state === "passed" &&
                    active.data?.revision_id !== p.revision_id && (
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={
                          mutate.isPending || active.isPending || active.isError
                        }
                        onClick={() =>
                          mutate.mutate(async () =>
                            unwrap(
                              await api.POST(
                                "/admin/ai/knowledge-packs/{revision_id}/activate",
                                {
                                  params: {
                                    path: { revision_id: p.revision_id },
                                    header: {
                                      ...csrfHeaders(),
                                      "Idempotency-Key": crypto.randomUUID(),
                                    },
                                  },
                                  body: {
                                    expected_active_revision_id:
                                      active.data?.revision_id ?? null,
                                  },
                                },
                              ),
                            ),
                          )
                        }
                      >
                        {tr("激活此版本", "Activate revision")}
                      </Button>
                    )}
                </div>
                {p.regression_results?.length ? (
                  <details className="mt-3 text-xs text-muted-foreground">
                    <summary className="cursor-pointer">
                      {tr("检索回归结果", "Retrieval regression results")}
                    </summary>
                    <ul className="mt-2 space-y-2">
                      {p.regression_results.map((r, i) => (
                        <li key={i}>
                          {r.passed ? "✓" : "×"} {r.query || r.code} · {r.code}
                        </li>
                      ))}
                    </ul>
                  </details>
                ) : null}
              </div>
            ))}
          </div>
        )}
        {packs.data?.has_more && (
          <Button
            className="mt-3"
            variant="ghost"
            onClick={() => setPackCursor(packs.data!.next_cursor!)}
          >
            {tr("更早版本", "More revisions")}
          </Button>
        )}
        {packCursor && (
          <Button variant="ghost" onClick={() => setPackCursor(undefined)}>
            {tr("回到首页", "First page")}
          </Button>
        )}
      </section>
      <Sheet
        open={!!selected}
        onOpenChange={(v) => {
          if (!v) setSelected(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {item?.title ?? tr("资料详情", "Reference details")}
            </SheetTitle>
            <SheetDescription>
              {tr(
                "核对适用范围、原文及使用许可，再作审核决定。",
                "Check applicability, source text and license before making a review decision.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 px-6 pb-6">
            {detail.isError ? (
              <ErrorNotice error={detail.error} />
            ) : !item ? (
              <Skeleton className="h-40" />
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-3">
                  {status(item.state)}
                  {manage && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setReplacement(item);
                        setSelected(undefined);
                        setUpload(true);
                      }}
                    >
                      {tr("上传新版本", "Upload new revision")}
                    </Button>
                  )}
                </div>
                <dl className="grid grid-cols-[auto_1fr] gap-x-5 gap-y-3 text-sm">
                  <dt className="text-muted-foreground">
                    {tr("版本", "Version")}
                  </dt>
                  <dd>{item.document_version}</dd>
                  <dt className="text-muted-foreground">
                    {tr("适用范围", "Applies to")}
                  </dt>
                  <dd>{item.applicability}</dd>
                  <dt className="text-muted-foreground">
                    {tr("来源", "Source")}
                  </dt>
                  <dd className="min-w-0 break-all">
                    <a
                      href={item.canonical_url}
                      target="_blank"
                      rel="noreferrer"
                      className="text-primary underline"
                    >
                      {item.publisher} ↗
                    </a>
                  </dd>
                  <dt className="text-muted-foreground">
                    {tr("使用许可", "License")}
                  </dt>
                  <dd>{item.license_note}</dd>
                  <dt className="text-muted-foreground">SHA-256</dt>
                  <dd className="break-all font-mono text-xs">
                    {item.checksum}
                  </dd>
                </dl>
                {item.review_reason && (
                  <p className="rounded-lg bg-muted p-3 text-sm">
                    {item.review_reason}
                  </p>
                )}
                {item.failure_code && (
                  <p role="alert" className="text-sm text-destructive">
                    {item.failure_code}
                  </p>
                )}
                <section className="space-y-3">
                  <h3 className="text-sm font-semibold">
                    {tr("原文预览", "Source text preview")}
                  </h3>
                  {chunks.isError ? (
                    <ErrorNotice error={chunks.error} />
                  ) : chunks.isPending ? (
                    <Skeleton className="h-32" />
                  ) : chunks.data?.items.length ? (
                    chunks.data.items.map((c) => (
                      <article
                        key={c.chunk_id}
                        className="rounded-lg border p-4"
                      >
                        <p className="mb-2 text-xs font-medium text-muted-foreground">
                          {c.page ? `${tr("页", "Page")} ${c.page}` : c.section}
                        </p>
                        <p className="whitespace-pre-wrap break-words text-sm leading-6">
                          {c.text}
                        </p>
                      </article>
                    ))
                  ) : (
                    <p className="text-sm text-muted-foreground">
                      {tr(
                        "扫描与提取完成后可预览原文。",
                        "Preview is available after scanning and extraction.",
                      )}
                    </p>
                  )}
                  {chunks.data?.has_more && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setChunkCursor(chunks.data!.next_cursor!)}
                    >
                      {tr("下一组原文", "Next excerpts")}
                    </Button>
                  )}
                  {chunkCursor && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setChunkCursor(undefined)}
                    >
                      {tr("回到开头", "Back to start")}
                    </Button>
                  )}
                </section>
                {((manage &&
                  [
                    "uploaded",
                    "scan_failed",
                    "extraction_failed",
                    "pending_review",
                  ].includes(item.state)) ||
                  (publish &&
                    ["pending_review", "approved", "superseded"].includes(
                      item.state,
                    ))) && (
                  <div className="space-y-3 border-t pt-5">
                    <Field label={tr("操作说明", "Decision note")}>
                      <Textarea
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                        placeholder={tr(
                          "说明扫描用途、审核依据或撤回原因",
                          "Describe ingestion purpose, review findings or withdrawal reason",
                        )}
                      />
                    </Field>
                    <div className="flex flex-wrap gap-2">
                      {manage &&
                        [
                          "uploaded",
                          "scan_failed",
                          "extraction_failed",
                        ].includes(item.state) && (
                          <Button
                            disabled={!reason.trim() || mutate.isPending}
                            onClick={() => command("ingest")}
                          >
                            {tr("扫描并提取", "Scan and extract")}
                          </Button>
                        )}
                      {publish && item.state === "pending_review" && (
                        <Button
                          disabled={!reason.trim() || mutate.isPending}
                          onClick={() => command("approve")}
                        >
                          {tr("批准此来源", "Approve reference")}
                        </Button>
                      )}
                      {manage && item.state === "pending_review" && (
                        <Button
                          variant="outline"
                          disabled={!reason.trim() || mutate.isPending}
                          onClick={() => command("reject")}
                        >
                          {tr("拒绝", "Reject")}
                        </Button>
                      )}
                      {publish &&
                        ["approved", "superseded"].includes(item.state) && (
                          <Button
                            variant="destructive"
                            disabled={!reason.trim() || mutate.isPending}
                            onClick={() => command("withdraw")}
                          >
                            {tr("撤回来源", "Withdraw reference")}
                          </Button>
                        )}
                    </div>
                    {mutate.isError && <ErrorNotice error={mutate.error} />}
                  </div>
                )}
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={upload} onOpenChange={setUpload}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {tr("上传官方资料", "Upload official reference")}
            </SheetTitle>
            <SheetDescription>
              {tr(
                "只接受显式上传，链接仅记录来源，不自动抓取网页。",
                "Explicit uploads only. The URL records provenance; it does not trigger crawling.",
              )}
            </SheetDescription>
          </SheetHeader>
          <form
            className="space-y-4 px-6 pb-6"
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              const tags = String(form.get("domain_tags"))
                .split(",")
                .map((x) => x.trim())
                .filter(Boolean);
              form.set("domain_tags", JSON.stringify(tags));
              mutate.mutate(async () => {
                const source = unwrap(
                  await api.POST("/admin/ai/knowledge-sources", {
                    params: {
                      header: {
                        ...csrfHeaders(),
                        "Idempotency-Key": crypto.randomUUID(),
                      },
                    },
                    body: form as unknown as components["schemas"]["KickoffKnowledgeUpload"],
                    bodySerializer: (b) => b as unknown as FormData,
                  }),
                );
                setUpload(false);
                setSelected(source.source_id);
                setChunkCursor(undefined);
              });
            }}
          >
            <Field
              label={tr("原始文件 · 最大 64 MB", "Original file · up to 64 MB")}
            >
              <Input name="file" type="file" accept=".pdf,.md,.txt" required />
            </Field>
            {(
              [
                ["title", "资料名称", "Title"],
                ["publisher", "发布方", "Publisher"],
                ["canonical_url", "官方来源 URL", "Official source URL"],
                [
                  "document_version",
                  "文档版本 / 发布日期",
                  "Document version / publication date",
                ],
                [
                  "applicability",
                  "适用型号与代际",
                  "Applicable models and generations",
                ],
                [
                  "domain_tags",
                  "领域标签（逗号分隔）",
                  "Domain tags (comma separated)",
                ],
              ] as const
            ).map(([name, cn, en]) => (
              <Field key={name} label={tr(cn, en)}>
                <Input
                  name={name}
                  defaultValue={
                    replacement
                      ? name === "domain_tags"
                        ? replacement.domain_tags.join(", ")
                        : name === "document_version"
                          ? ""
                          : replacement[name]
                      : undefined
                  }
                  type={name === "canonical_url" ? "url" : "text"}
                  required
                />
              </Field>
            ))}
            <Field label={tr("许可与使用范围说明", "License and usage scope")}>
              <Textarea
                name="license_note"
                required
                defaultValue={replacement?.license_note}
              />
              {replacement && (
                <input
                  type="hidden"
                  name="supersedes_revision_id"
                  value={replacement.source_revision_id}
                />
              )}
            </Field>
            <Button className="w-full" disabled={mutate.isPending}>
              {mutate.isPending ? (
                <Loader2 className="animate-spin" />
              ) : (
                <Upload />
              )}
              {tr("保存为待扫描来源", "Save for scanning")}
            </Button>
            {mutate.isError && <ErrorNotice error={mutate.error} />}
          </form>
        </SheetContent>
      </Sheet>
    </div>
  );
}
