import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import {
  ArrowUp,
  ChevronRight,
  Loader2,
  Maximize2,
  Minimize2,
  Plus,
  Sparkles,
  Square,
  X,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@keel/ui/components/popover";
import { Textarea } from "@keel/ui/components/textarea";
import { useSearchParams } from "@/routing";
import { useSession } from "../auth/session";
import { DateValue } from "../admin/common";
import { FlowErrorNotice } from "./Notice";

type Reply = components["schemas"]["ScriptBatchLogAnalysis"];
type Turn = {
  id: string;
  question: string;
  status: "pending" | "ready" | "failed" | "stopped";
  reply?: Reply;
  error?: string;
};
const visibleTurns = 12;

export function TaskLogAsk(props: {
  project: string;
  batch: string;
  unit?: string;
  execution: string;
  label: string;
}) {
  const { session } = useSession();
  const [params] = useSearchParams();
  const storageKey = [
    "flows-task-log-ask",
    session?.user.user_id,
    props.project,
    params.get("deployment_id"),
    props.batch,
    props.unit || "batch",
    props.execution,
  ].join(":");
  return <LogAskCard key={storageKey} {...props} storageKey={storageKey} />;
}

function LogAskCard({
  project,
  batch,
  unit,
  label,
  storageKey,
}: {
  project: string;
  batch: string;
  unit?: string;
  label: string;
  storageKey: string;
}) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const [wide, setWide] = useState(false);
  const [draft, setDraft] = useState("");
  const [turns, setTurns] = useState<Turn[]>(() => {
    try {
      return (
        JSON.parse(sessionStorage.getItem(storageKey) || "[]") as Turn[]
      ).map((turn) =>
        turn.status === "pending" ? { ...turn, status: "stopped" } : turn,
      );
    } catch {
      return [];
    }
  });
  const active = useRef<{ id: string; controller: AbortController } | null>(
    null,
  );
  const input = useRef<HTMLTextAreaElement>(null);
  const thread = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const pending = turns.some((turn) => turn.status === "pending");
  const runtime = useQuery({
    queryKey: ["flows-wb", project, "task-log-ai-context"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/context", {
          signal,
          params: { header: { "X-Project-ID": project } },
        }),
      ),
    enabled: open,
    retry: false,
    staleTime: 60000,
  });

  useEffect(() => () => active.current?.controller.abort(), []);
  useEffect(() => {
    try {
      if (turns.length)
        sessionStorage.setItem(storageKey, JSON.stringify(turns));
      else sessionStorage.removeItem(storageKey);
    } catch {
      // Conversation remains usable in memory when browser storage is unavailable.
    }
  }, [storageKey, turns]);
  useEffect(() => {
    if (open && follow.current && thread.current)
      thread.current.scrollTop = thread.current.scrollHeight;
  }, [open, turns]);

  const patch = (id: string, change: Partial<Turn>) =>
    setTurns((current) =>
      current.map((turn) => (turn.id === id ? { ...turn, ...change } : turn)),
    );
  function stop() {
    const request = active.current;
    if (!request) return;
    active.current = null;
    request.controller.abort();
    patch(request.id, { status: "stopped" });
  }
  async function ask(text = draft) {
    const question = text.trim();
    if (!question || active.current || !runtime.data?.ai_configured) return;
    const id = crypto.randomUUID();
    const controller = new AbortController();
    active.current = { id, controller };
    follow.current = true;
    const previous = turns
      .filter((turn) => turn.reply)
      .slice(-4)
      .map((turn) => ({
        question: Array.from(turn.question).slice(0, 1000).join(""),
        answer: Array.from(turn.reply!.summary).slice(0, 1200).join(""),
      }));
    setTurns((current) => [
      ...current.slice(-(visibleTurns - 1)),
      { id, question, status: "pending" },
    ]);
    setDraft("");
    try {
      const reply = unwrap(
        await api.POST("/flows/script-batches/{batch_id}/log-analysis", {
          signal: controller.signal,
          params: {
            header: { "X-Project-ID": project, ...csrfHeaders() },
            path: { batch_id: batch },
          },
          body: {
            language: i18n.resolvedLanguage?.startsWith("zh")
              ? "zh-CN"
              : "en-US",
            unit_id: unit,
            question,
            previous_turns: previous.length ? previous : undefined,
          },
        }),
      );
      if (!controller.signal.aborted) patch(id, { status: "ready", reply });
    } catch (err) {
      if (!controller.signal.aborted)
        patch(id, {
          status: "failed",
          error: err instanceof Error ? err.message : String(err),
        });
    } finally {
      if (active.current?.id === id) active.current = null;
    }
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button size="sm" variant="outline">
          <Sparkles className="size-4" />
          {t("record.askLogs")}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        sideOffset={8}
        aria-label={t("record.askLogs")}
        className={`flex h-[min(36rem,var(--radix-popover-content-available-height))] max-w-[calc(100vw-2rem)] flex-col gap-0 overflow-hidden rounded-xl p-0 shadow-lg ${wide ? "w-[520px]" : "w-[400px]"}`}
      >
        <header className="flex h-12 shrink-0 items-center justify-between gap-2 border-b px-3">
          <div className="flex min-w-0 items-center gap-2">
            <span className="rounded-md bg-primary/10 p-1.5 text-primary">
              <Sparkles className="size-3.5" />
            </span>
            <h3 className="text-sm font-semibold">{t("record.askLogs")}</h3>
          </div>
          <div className="flex items-center gap-0.5">
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("wb.aiNewChat")}
              title={t("wb.aiNewChat")}
              onClick={() => {
                stop();
                setTurns([]);
                setDraft("");
                input.current?.focus();
              }}
            >
              <Plus className="size-3.5" />
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("wb.aiResize")}
              title={t("wb.aiResize")}
              aria-pressed={wide}
              onClick={() => setWide((value) => !value)}
            >
              {wide ? (
                <Minimize2 className="size-3.5" />
              ) : (
                <Maximize2 className="size-3.5" />
              )}
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("close")}
              title={t("close")}
              onClick={() => setOpen(false)}
            >
              <X className="size-4" />
            </Button>
          </div>
        </header>
        <div
          ref={thread}
          className="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain bg-muted/10 px-4 py-3"
          onScroll={(e) => {
            const el = e.currentTarget;
            follow.current =
              el.scrollHeight - el.scrollTop - el.clientHeight < 40;
          }}
        >
          <FlowErrorNotice
            error={runtime.error}
            retry={() => void runtime.refetch()}
          />
          {runtime.data && !runtime.data.ai_configured && (
            <p className="text-sm text-muted-foreground">
              {t("wb.aiUnavailable")}
            </p>
          )}
          {runtime.data?.ai_configured && !turns.length && (
            <div className="space-y-2 pt-2">
              {(["askPlaceholder", "askEvidencePrompt"] as const).map((key) => (
                <Button
                  key={key}
                  variant="outline"
                  className="h-auto min-h-10 w-full justify-between gap-2 px-3 py-2 text-left"
                  onClick={() => {
                    setDraft(t("record." + key));
                    input.current?.focus();
                  }}
                >
                  <span className="whitespace-normal">
                    {t("record." + key)}
                  </span>
                  <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" />
                </Button>
              ))}
            </div>
          )}
          {turns.map((turn) => (
            <article
              key={turn.id}
              className="space-y-2"
              data-testid="log-ask-turn"
            >
              <p className="ml-6 whitespace-pre-wrap break-words rounded-xl rounded-br-sm border bg-surface px-3 py-2 text-sm leading-6">
                {turn.question}
              </p>
              {turn.status === "pending" && (
                <p
                  role="status"
                  className="flex items-center gap-2 py-1 text-sm text-muted-foreground"
                >
                  <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
                  {t("record.analyzing")}
                </p>
              )}
              {turn.status === "stopped" && (
                <p className="text-sm text-muted-foreground">
                  {t("wb.aiStopped")}
                </p>
              )}
              {turn.status === "failed" && (
                <div className="space-y-1">
                  <p
                    role="alert"
                    className="break-words text-sm text-destructive"
                  >
                    {turn.error}
                  </p>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={pending}
                    onClick={() => void ask(turn.question)}
                  >
                    {t("wb.retry")}
                  </Button>
                </div>
              )}
              {turn.reply && <LogAnswer reply={turn.reply} />}
            </article>
          ))}
        </div>
        <form
          className="shrink-0 space-y-2 border-t bg-surface px-3 py-3"
          onSubmit={(e) => {
            e.preventDefault();
            void ask();
          }}
        >
          <p className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
            <span className="shrink-0">
              {t(unit ? "record.currentTargetLogs" : "record.batchLogs")}
            </span>
            <span
              className="truncate rounded-md border px-1.5 py-0.5"
              title={label}
            >
              {label}
            </span>
          </p>
          <div className="overflow-hidden rounded-xl border bg-background shadow-sm focus-within:border-primary/50 focus-within:ring-2 focus-within:ring-primary/10">
            <Textarea
              ref={input}
              aria-label={t("record.logQuestion")}
              placeholder={t("record.askPlaceholder")}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              maxLength={2000}
              rows={2}
              className="max-h-32 min-h-16 resize-none rounded-none border-0 bg-transparent shadow-none focus-visible:ring-0"
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  void ask();
                }
              }}
            />
            <div className="flex items-center justify-between gap-2 px-2 pb-2">
              <span className="rounded-md bg-muted px-2 py-1 text-xs font-medium">
                Ask
              </span>
              {pending ? (
                <Button
                  type="button"
                  size="icon-sm"
                  variant="secondary"
                  onClick={stop}
                  aria-label={t("record.stopAsk")}
                  title={t("record.stopAsk")}
                >
                  <Square className="size-3.5" />
                </Button>
              ) : (
                <Button
                  type="submit"
                  size="icon-sm"
                  aria-label={t("record.ask")}
                  title={t("record.ask")}
                  disabled={!draft.trim() || !runtime.data?.ai_configured}
                >
                  <ArrowUp className="size-4" />
                </Button>
              )}
            </div>
          </div>
        </form>
      </PopoverContent>
    </Popover>
  );
}

function LogAnswer({ reply }: { reply: Reply }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2 text-sm" data-testid="log-ask-answer">
      <div className="flex gap-2">
        <Sparkles className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
        <div className="min-w-0 break-words [&_p]:mb-2 [&_li]:my-0.5 [&_ol]:list-decimal [&_ul]:list-disc [&_ol]:pl-4 [&_ul]:pl-4 [&_pre]:overflow-auto">
          <Markdown
            remarkPlugins={[remarkGfm]}
            skipHtml
            components={{
              a: ({ children }) => <span>{children}</span>,
              img: () => null,
            }}
          >
            {reply.summary}
          </Markdown>
        </div>
      </div>
      {(reply.findings.length > 0 ||
        reply.evidence.length > 0 ||
        reply.next_checks.length > 0) && (
        <details className="rounded-md border px-2.5 py-2 text-xs">
          <summary className="cursor-pointer font-medium">
            {t("record.logEvidence")} ·{" "}
            {t("record.analyzedLines", { count: reply.log_count })}
          </summary>
          <div className="mt-2 space-y-2">
            {reply.findings.map((item, index) => (
              <p key={index}>
                {item.message}
                {item.lines.length > 0 && (
                  <span className="ml-1 text-muted-foreground">
                    {t("record.evidence", { lines: item.lines.join(", ") })}
                  </span>
                )}
              </p>
            ))}
            {reply.evidence.map((line) => (
              <div key={line.line} className="border-t pt-1.5">
                <div className="flex flex-wrap gap-x-2 text-muted-foreground">
                  <span>#{line.line}</span>
                  {line.unit && <span>{line.unit}</span>}
                  {line.level && <span>{line.level}</span>}
                  {line.at && <DateValue value={line.at} />}
                </div>
                <p className="whitespace-pre-wrap break-words font-mono">
                  {line.message}
                </p>
              </div>
            ))}
            {!!reply.next_checks.length && (
              <div>
                <strong>{t("record.nextChecks")}</strong>
                <ul className="list-disc pl-4">
                  {reply.next_checks.map((item, index) => (
                    <li key={index}>{item}</li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        </details>
      )}
    </div>
  );
}
