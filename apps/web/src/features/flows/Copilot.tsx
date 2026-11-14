import { useEffect, useRef, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import {
  Sparkles,
  ArrowUp,
  Square,
  Plus,
  X,
  FileCode2,
  Workflow,
  Check,
  Undo2,
  Copy,
  Loader2,
  MessageSquare,
  Pencil,
  ListChecks,
  Wrench,
  ChevronDown,
  Maximize2,
  Minimize2,
} from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { projectFromURL } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Textarea } from "@keel/ui/components/textarea";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { CodeDiff } from "./CodeEditor";
import { FlowErrorNotice } from "./Notice";
import {
  flowDocument,
  patchFlow,
  scriptField,
  type FlowTask,
} from "./document";
import { useSearchParams } from "@/routing";

type Reply = components["schemas"]["FlowAssistantResponse"];
type Mode = "ask" | "edit" | "plan" | "fix";
type Turn = {
  id: string;
  prompt: string;
  mode: Mode;
  target: string;
  snapshot: string;
  candidate?: string;
  reply?: Reply;
  error?: string;
  status: "pending" | "ready" | "cancelled" | "error";
  applied?: boolean;
};
const modes = [
  { id: "ask", icon: MessageSquare },
  { id: "edit", icon: Pencil },
  { id: "plan", icon: ListChecks },
  { id: "fix", icon: Wrench },
] as const;
function CodeBlock({ children }: { children: ReactNode }) {
  const pre = useRef<HTMLPreElement>(null);
  const { t } = useTranslation();
  return (
    <div className="group relative my-3 overflow-hidden rounded-lg border bg-muted/40">
      <Button
        variant="ghost"
        size="icon"
        className="absolute right-1 top-1 z-10 size-7 bg-surface/90"
        aria-label={t("wb.aiCopy")}
        onClick={async () => {
          try {
            if (navigator.clipboard)
              await navigator.clipboard.writeText(
                pre.current?.textContent || "",
              );
            else {
              const selection = window.getSelection();
              const range = document.createRange();
              if (pre.current) {
                range.selectNodeContents(pre.current);
                selection?.removeAllRanges();
                selection?.addRange(range);
              }
              if (!document.execCommand("copy"))
                throw new Error(t("wb.aiCopyManual"));
            }
            toast.success(t("wb.aiCopied"));
          } catch (e) {
            toast.error(e instanceof Error ? e.message : t("wb.aiCopyManual"));
          }
        }}
      >
        <Copy className="size-3.5" />
      </Button>
      <pre
        ref={pre}
        className="max-h-80 overflow-auto p-3 pr-9 text-xs leading-5"
      >
        {children}
      </pre>
    </div>
  );
}
function problems(value: unknown): string {
  if (Array.isArray(value))
    return value.map(problems).filter(Boolean).join("\n");
  if (value && typeof value === "object") {
    const v = value as Record<string, unknown>;
    return typeof v.constraints === "string"
      ? v.constraints
      : typeof v.message === "string"
        ? v.message
        : "";
  }
  return "";
}
function Answer({ text }: { text: string }) {
  return (
    <div
      data-testid="copilot-answer"
      className="min-w-0 break-words text-sm leading-6 [&_p]:my-2 [&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-5 [&_li]:my-1 [&_h1]:mt-4 [&_h1]:font-semibold [&_h2]:mt-4 [&_h2]:font-semibold [&_h3]:mt-3 [&_h3]:font-semibold [&_table]:my-3 [&_table]:block [&_table]:overflow-x-auto [&_td]:border [&_td]:p-2 [&_th]:border [&_th]:p-2 [&_blockquote]:border-l-2 [&_blockquote]:pl-3 [&_blockquote]:text-muted-foreground [&_code]:font-mono [&_code]:text-xs"
    >
      <Markdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        components={{
          pre: ({ children }) => <CodeBlock>{children}</CodeBlock>,
          a: ({ children }) => (
            <span className="font-medium text-primary">{children}</span>
          ),
          img: ({ alt }) => (
            <span className="text-muted-foreground">{alt}</span>
          ),
        }}
      >
        {text}
      </Markdown>
    </div>
  );
}
export function Copilot({
  source,
  task,
  editable,
  onApply,
  onClose,
  aiConfigured,
  storageKey,
  wide,
  onResize,
}: {
  source: string;
  task?: FlowTask;
  editable: boolean;
  onApply: (source: string) => void;
  onClose: () => void;
  aiConfigured: boolean;
  storageKey: string;
  wide: boolean;
  onResize: () => void;
}) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const [params] = useSearchParams();
  const [prompt, setPrompt] = useState("");
  const [mode, setMode] = useState<Mode>(
    params.has("fix_execution_id") && editable ? "fix" : "ask",
  );
  const [scope, setScope] = useState<"task" | "flow">(task ? "task" : "flow");
  const [execution, setExecution] = useState(
    params.get("fix_execution_id") || "",
  );
  const [taskRun, setTaskRun] = useState(params.get("task_run_id") || "");
  const [showExecutions, setShowExecutions] = useState(false);
  const [cursor, setCursor] = useState<string>();
  const [turns, setTurns] = useState<Turn[]>(() => {
    try {
      return (
        JSON.parse(sessionStorage.getItem(storageKey) || "[]") as Turn[]
      ).map((v) =>
        v.status === "pending" ? { ...v, status: "cancelled" } : v,
      );
    } catch {
      return [];
    }
  });
  const [review, setReview] = useState<Turn>();
  const [storageError, setStorageError] = useState<unknown>();
  const controller = useRef<AbortController | null>(null);
  const activeId = useRef<string | undefined>(undefined);
  const scroll = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const parsed = flowDocument(source);
  const flowId = parsed.error ? "" : String(parsed.doc.getIn(["id"]) || "");
  const busy = turns.some((v) => v.status === "pending");
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(turns));
      setStorageError(undefined);
    } catch (e) {
      setStorageError(e);
    }
  }, [turns, storageKey]);
  useEffect(() => {
    if (follow.current) end.current?.scrollIntoView({ block: "nearest" });
  }, [turns]);
  const executions = useQuery({
    queryKey: ["flows-wb", project, "copilot-executions", flowId, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { flow_id: flowId, limit: 20, cursor },
          },
        }),
      ),
    enabled: showExecutions && !!flowId && flowId !== "untitled_flow",
  });
  const selectedExecution = executions.data?.items.find(
    (v) => v.execution_id === execution,
  );
  const patchTurn = (id: string, patch: Partial<Turn>) =>
    setTurns((prev) => prev.map((v) => (v.id === id ? { ...v, ...patch } : v)));
  const cancel = () => {
    controller.current?.abort();
    if (activeId.current) patchTurn(activeId.current, { status: "cancelled" });
    activeId.current = undefined;
  };
  const send = async (text = prompt, requestedMode = mode) => {
    if (!text.trim() || busy || !aiConfigured) return;
    const selected = scope === "task" ? task : undefined;
    const snapshot = source;
    const id = crypto.randomUUID();
    const abort = new AbortController();
    controller.current = abort;
    activeId.current = id;
    follow.current = true;
    const target = selected?.id || flowId || t("wb.aiFlowScope");
    const turn: Turn = {
      id,
      prompt: text,
      mode: requestedMode,
      target,
      snapshot,
      status: "pending",
    };
    const messages = turns
      .filter((v) => v.reply)
      .flatMap((v) => [
        { role: "user" as const, content: v.prompt },
        {
          role: "assistant" as const,
          content:
            v.reply!.explanation +
            (v.reply!.script ? "\n```\n" + v.reply!.script + "\n```" : "") +
            (v.reply!.yaml ? "\n```yaml\n" + v.reply!.yaml + "\n```" : ""),
        },
      ]);
    setTurns((prev) => [...prev, turn]);
    setPrompt("");
    try {
      const reply = unwrap(
        await api.POST("/flows/assistant", {
          signal: abort.signal,
          body: {
            prompt: text,
            source: snapshot,
            mode: requestedMode,
            messages,
            task_path: selected ? JSON.stringify(selected.path) : undefined,
            execution_id: execution || undefined,
            task_run_id: taskRun || undefined,
          },
        }),
      );
      if (abort.signal.aborted) return;
      let candidate = reply.yaml || undefined;
      const field = scriptField(selected?.type);
      if (!candidate && reply.script && selected && field)
        candidate = patchFlow(
          snapshot,
          [...selected.path, field],
          field === "commands" ? [reply.script] : reply.script,
        );
      patchTurn(id, { status: "ready", reply, candidate });
    } catch (e) {
      if (!abort.signal.aborted)
        patchTurn(id, {
          status: "error",
          error: e instanceof Error ? e.message : String(e),
        });
    } finally {
      if (activeId.current === id) activeId.current = undefined;
    }
  };
  const chooseSuggestion = (selectedMode: Mode, key: string) => {
    setMode(selectedMode);
    if (selectedMode === "plan") setScope("flow");
    if (selectedMode === "fix" && !execution) setShowExecutions(true);
    setPrompt(t(key));
  };
  return (
    <>
      <div className="flex h-12 shrink-0 items-center justify-between border-b px-4">
        <span className="flex items-center gap-2 text-sm font-semibold">
          <span className="rounded-md bg-primary/10 p-1.5 text-primary">
            <Sparkles className="size-3.5" />
          </span>
          {t("wb.copilot")}
        </span>
        <div className="flex gap-0.5">
          <Button
            size="icon"
            variant="ghost"
            className="size-7"
            aria-label={t("wb.aiNewChat")}
            onClick={() => {
              cancel();
              setTurns([]);
              setPrompt("");
            }}
          >
            <Plus className="size-3.5" />
          </Button>
          <Button
            size="icon"
            variant="ghost"
            className="size-7"
            aria-label={t("wb.aiResize")}
            onClick={onResize}
          >
            {wide ? (
              <Minimize2 className="size-3.5" />
            ) : (
              <Maximize2 className="size-3.5" />
            )}
          </Button>
          <Button
            size="icon"
            variant="ghost"
            className="size-7"
            aria-label={t("wb.aiClose")}
            onClick={onClose}
          >
            <X className="size-3.5" />
          </Button>
        </div>
      </div>
      <div className="flex min-h-0 flex-1 flex-col bg-muted/10">
        <div
          ref={scroll}
          className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4"
          onScroll={() => {
            const el = scroll.current;
            if (el)
              follow.current =
                el.scrollHeight - el.scrollTop - el.clientHeight < 100;
          }}
        >
          {turns.length === 0 ? (
            <div className="space-y-5 pt-6">
              <div>
                <span className="mb-3 inline-flex rounded-xl border bg-surface p-3 text-primary">
                  <Sparkles className="size-6" />
                </span>
                <h2 className="text-lg font-semibold tracking-tight">
                  {t("wb.aiWelcome")}
                </h2>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">
                  {t("wb.aiWelcomeHint")}
                </p>
              </div>
              <div className="space-y-2">
                {(
                  [
                    {
                      mode: "ask",
                      icon: MessageSquare,
                      label: "aiExplainTask",
                      prompt: "aiExplainPrompt",
                    },
                    {
                      mode: "edit",
                      icon: Pencil,
                      label: "aiImproveTask",
                      prompt: "aiImprovePrompt",
                    },
                    {
                      mode: "plan",
                      icon: ListChecks,
                      label: "aiPlanTask",
                      prompt: "aiPlanPrompt",
                    },
                    {
                      mode: "fix",
                      icon: Wrench,
                      label: "aiFixTask",
                      prompt: "aiFixPrompt",
                    },
                  ] as const
                ).map((v) => (
                  <button
                    key={v.mode}
                    className="flex w-full items-center gap-3 rounded-lg border bg-surface px-3 py-3 text-left text-sm transition-colors hover:border-primary/30 hover:bg-primary/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
                    disabled={!editable && v.mode !== "ask"}
                    onClick={() => chooseSuggestion(v.mode, "wb." + v.prompt)}
                  >
                    <v.icon className="size-4 shrink-0 text-muted-foreground" />
                    <span>{t("wb." + v.label)}</span>
                    <ChevronDown className="ml-auto size-3.5 -rotate-90 text-muted-foreground" />
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <div className="space-y-6">
              {turns.map((turn) => (
                <section
                  key={turn.id}
                  className="space-y-3"
                  data-testid="copilot-turn"
                >
                  <div className="ml-5 rounded-xl rounded-br-sm border bg-surface px-3 py-2.5">
                    <div className="mb-1 flex items-center gap-2 text-[11px] text-muted-foreground">
                      <span>{t("wb." + turn.mode)}</span>
                      <span className="truncate">{turn.target}</span>
                    </div>
                    <p className="whitespace-pre-wrap break-words text-sm leading-6">
                      {turn.prompt}
                    </p>
                  </div>
                  <div className="flex gap-2.5">
                    <Sparkles className="mt-1 size-4 shrink-0 text-primary" />
                    <div className="min-w-0 flex-1">
                      {turn.status === "pending" ? (
                        <p className="flex items-center gap-2 py-2 text-sm text-muted-foreground">
                          <Loader2 className="size-3.5 animate-spin" />
                          {t("wb.aiGenerating")}
                        </p>
                      ) : turn.status === "cancelled" ? (
                        <p className="text-xs text-muted-foreground">
                          {t("wb.aiStopped")}
                        </p>
                      ) : turn.status === "error" ? (
                        <div className="space-y-2">
                          <p className="break-words text-sm text-destructive">
                            {turn.error}
                          </p>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={busy}
                            onClick={() => void send(turn.prompt, turn.mode)}
                          >
                            {t("wb.retry")}
                          </Button>
                        </div>
                      ) : (
                        <>
                          <Answer text={turn.reply?.explanation || ""} />
                          {turn.candidate &&
                            turn.candidate !== turn.snapshot && (
                              <div
                                className="mt-3 overflow-hidden rounded-lg border bg-surface"
                                data-testid="copilot-proposal"
                              >
                                <div className="flex items-center gap-2 border-b bg-muted/30 px-3 py-2 text-xs font-medium">
                                  <FileCode2 className="size-3.5 text-primary" />
                                  <span className="min-w-0 flex-1 truncate">
                                    {turn.target}
                                  </span>
                                  <span
                                    className={
                                      turn.reply?.valid
                                        ? "text-success"
                                        : "text-muted-foreground"
                                    }
                                  >
                                    {turn.reply?.valid
                                      ? t("wb.valid")
                                      : t("wb.aiReviewNeeded")}
                                  </span>
                                </div>
                                {!turn.reply?.valid &&
                                  problems(turn.reply?.validation) && (
                                    <details className="border-b px-3 py-2 text-xs">
                                      <summary className="cursor-pointer text-destructive">
                                        {t("wb.problems")}
                                      </summary>
                                      <p className="mt-2 whitespace-pre-wrap leading-5 text-muted-foreground">
                                        {problems(turn.reply?.validation)}
                                      </p>
                                    </details>
                                  )}
                                {turn.applied ? (
                                  <div className="flex items-center justify-between gap-2 px-3 py-2">
                                    <span className="flex items-center gap-1 text-xs text-success">
                                      <Check className="size-3" />
                                      {t("wb.aiDraftApplied")}
                                    </span>
                                    <Button
                                      size="sm"
                                      variant="ghost"
                                      disabled={
                                        !editable || source !== turn.candidate
                                      }
                                      onClick={() => {
                                        onApply(turn.snapshot);
                                        patchTurn(turn.id, { applied: false });
                                      }}
                                    >
                                      <Undo2 className="size-3" />
                                      {t("wb.aiUndo")}
                                    </Button>
                                  </div>
                                ) : (
                                  <div className="space-y-2 px-3 py-3">
                                    <p className="text-xs text-muted-foreground">
                                      {t("wb.aiProposalHint")}
                                    </p>
                                    <Button
                                      size="sm"
                                      className="w-full"
                                      variant="outline"
                                      onClick={() => setReview(turn)}
                                    >
                                      {t("wb.aiViewChanges")}
                                    </Button>
                                    {source !== turn.snapshot && (
                                      <p className="text-xs text-muted-foreground">
                                        {t("wb.aiOutdated")}
                                      </p>
                                    )}
                                  </div>
                                )}
                              </div>
                            )}
                          {turn.reply &&
                            !turn.candidate &&
                            (turn.reply.script || turn.reply.yaml) && (
                              <div className="mt-2">
                                <p className="text-xs text-muted-foreground">
                                  {t("wb.aiCodeOnly")}
                                </p>
                                <Answer
                                  text={
                                    "```\n" +
                                    (turn.reply.yaml || turn.reply.script) +
                                    "\n```"
                                  }
                                />
                              </div>
                            )}
                        </>
                      )}
                    </div>
                  </div>
                </section>
              ))}
            </div>
          )}
          <div ref={end} />
        </div>
        <div className="shrink-0 space-y-3 border-t bg-surface p-3">
          <FlowErrorNotice error={storageError} />
          <div className="flex flex-wrap items-center gap-1.5 text-xs">
            <button
              className={
                "flex items-center gap-1 rounded-md border px-2 py-1 transition-colors hover:bg-muted " +
                (scope === "flow"
                  ? "border-primary/30 bg-primary/5 text-primary"
                  : "text-muted-foreground")
              }
              aria-pressed={scope === "flow"}
              onClick={() => setScope("flow")}
            >
              <Workflow className="size-3" />
              {flowId || t("wb.aiFlowScope")}
            </button>
            {task && (
              <button
                className={
                  "flex max-w-full items-center gap-1 rounded-md border px-2 py-1 transition-colors hover:bg-muted " +
                  (scope === "task"
                    ? "border-primary/30 bg-primary/5 text-primary"
                    : "text-muted-foreground")
                }
                aria-pressed={scope === "task"}
                onClick={() => setScope("task")}
              >
                <FileCode2 className="size-3 shrink-0" />
                <span className="truncate">{task.id}</span>
              </button>
            )}
            <Button
              size="sm"
              variant="ghost"
              className="h-6 px-1.5 text-xs"
              onClick={() => setShowExecutions(!showExecutions)}
            >
              {execution
                ? t("wb.aiExecutionAttached")
                : t("wb.aiAttachExecution")}
            </Button>
            {execution && (
              <button
                className="rounded-sm p-1 hover:bg-muted"
                aria-label={t("wb.aiRemoveExecution")}
                onClick={() => {
                  setExecution("");
                  setTaskRun("");
                }}
              >
                <X className="size-3" />
              </button>
            )}
          </div>
          {showExecutions && (
            <div className="flex items-center gap-2">
              <Select
                value={execution || undefined}
                onValueChange={(v) => {
                  setExecution(v);
                  setTaskRun("");
                }}
              >
                <SelectTrigger
                  className="h-8 min-w-0 text-xs"
                  aria-label={t("wb.aiChooseExecution")}
                >
                  <SelectValue placeholder={t("wb.aiChooseExecution")}>
                    {selectedExecution
                      ? selectedExecution.native_state +
                        " · " +
                        new Date(
                          selectedExecution.started_at || "",
                        ).toLocaleString()
                      : execution
                        ? execution.slice(0, 10)
                        : undefined}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  {executions.data?.items.map((v) => (
                    <SelectItem value={v.execution_id} key={v.execution_id}>
                      {v.native_state} ·{" "}
                      {new Date(v.started_at || "").toLocaleString()} ·{" "}
                      {v.execution_id.slice(0, 6)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                size="sm"
                variant="ghost"
                disabled={!executions.data?.has_more}
                onClick={() =>
                  setCursor(executions.data?.next_cursor || undefined)
                }
              >
                {t("wb.next")}
              </Button>
            </div>
          )}
          <FlowErrorNotice
            error={showExecutions ? executions.error : undefined}
          />
          <div className="overflow-hidden rounded-xl border bg-background shadow-sm focus-within:border-primary/50 focus-within:ring-2 focus-within:ring-primary/10">
            <Textarea
              aria-label={t("wb.prompt")}
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              placeholder={t("wb.aiComposerHint")}
              className="max-h-40 min-h-24 resize-none rounded-none border-0 bg-transparent shadow-none focus-visible:ring-0"
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  void send();
                }
              }}
            />
            <div className="flex items-center justify-between gap-2 px-2 pb-2">
              <Tabs value={mode} onValueChange={(v) => setMode(v as Mode)}>
                <TabsList className="h-7 gap-0 bg-muted/60 p-0.5">
                  {modes.map((v) => (
                    <TabsTrigger
                      value={v.id}
                      key={v.id}
                      disabled={!editable && v.id !== "ask"}
                      className="gap-1 px-2 py-1 text-[11px]"
                    >
                      <v.icon className="size-3" />
                      {t("wb." + v.id)}
                    </TabsTrigger>
                  ))}
                </TabsList>
              </Tabs>
              {busy ? (
                <Button
                  size="icon"
                  className="size-7 shrink-0"
                  variant="secondary"
                  aria-label={t("wb.aiStop")}
                  onClick={cancel}
                >
                  <Square className="size-3" />
                </Button>
              ) : (
                <Button
                  size="icon"
                  className="size-7 shrink-0"
                  aria-label={t("wb.send")}
                  disabled={!prompt.trim() || !aiConfigured}
                  onClick={() => void send()}
                >
                  <ArrowUp className="size-3.5" />
                </Button>
              )}
            </div>
          </div>
          <p className="text-center text-[11px] text-muted-foreground">
            {t(aiConfigured ? "wb.aiComposerNote" : "wb.aiUnavailable")}
          </p>
        </div>
      </div>
      <Dialog
        open={!!review}
        onOpenChange={(v) => {
          if (!v) setReview(undefined);
        }}
      >
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>
              {t("wb.candidate")} · {review?.target}
            </DialogTitle>
            <DialogDescription>{t("wb.aiApplyHint")}</DialogDescription>
          </DialogHeader>
          <div className="h-[55vh]">
            <CodeDiff
              language="yaml"
              original={review?.snapshot || ""}
              modified={review?.candidate || ""}
            />
          </div>
          {review && source !== review.snapshot && !review.applied && (
            <p className="text-sm text-muted-foreground">
              {t("wb.aiOutdated")}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setReview(undefined)}>
              {t("wb.cancel")}
            </Button>
            <Button
              disabled={
                !editable || !review?.candidate || source !== review.snapshot
              }
              onClick={() => {
                if (!review?.candidate) return;
                onApply(review.candidate);
                patchTurn(review.id, { applied: true });
                setReview(undefined);
                toast.success(t("wb.aiApplied"));
              }}
            >
              {t("wb.apply")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
