import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { NativeState } from "./ExecutionState";
import { FlowErrorNotice } from "./Notice";
import { DateValue } from "../admin/common";
type Run = components["schemas"]["WorkbenchTaskRun"];
export function ExecutionLifecycle({
  histories,
  tasks,
  error,
  onTask,
  onNext,
}: {
  histories: components["schemas"]["WorkbenchStateTransition"][];
  tasks?: components["schemas"]["WorkbenchTaskRunPage"];
  error: unknown;
  onTask: (run: Run) => void;
  onNext: (cursor?: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="p-4">
      <h2 className="mb-3 text-sm font-semibold">{t("lc.executionHistory")}</h2>
      <ol className="mb-6 flex overflow-x-auto border-b pb-4">
        {histories.map((h, i) => (
          <li key={i} className="min-w-36 border-l-2 border-primary/30 px-4">
            <NativeState value={h.state} />
            <div className="mt-2">
              <DateValue value={h.at} />
            </div>
          </li>
        ))}
      </ol>
      <FlowErrorNotice error={error} />
      <h2 className="mb-3 text-sm font-semibold">{t("wb.taskRuns")}</h2>
      <div className="divide-y rounded-md border">
        {tasks?.items.map((run) => (
          <div
            key={run.task_run_id}
            className="grid gap-3 p-4 sm:grid-cols-[180px_minmax(0,1fr)_auto]"
          >
            <button
              className="text-left text-sm font-medium text-primary hover:underline"
              onClick={() => onTask(run)}
            >
              {run.task_id}
              <span className="mt-1 block text-xs font-normal text-muted-foreground">
                {t("lc.attemptCount", { count: run.attempts.length })}
              </span>
            </button>
            <ol className="flex flex-wrap gap-4">
              {run.histories.map((h, i) => (
                <li key={i} className="border-l pl-3 text-xs">
                  <NativeState value={h.state} />
                  <div className="mt-1">
                    <DateValue value={h.at} />
                  </div>
                </li>
              ))}
            </ol>
            <Button size="sm" variant="ghost" onClick={() => onTask(run)}>
              {t("lc.openLogs")}
            </Button>
          </div>
        ))}
      </div>
      <div className="mt-3 flex justify-end gap-2">
        <Button size="sm" variant="ghost" onClick={() => onNext(undefined)}>
          {t("p1.first")}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={!tasks?.has_more}
          onClick={() => onNext(tasks?.next_cursor || undefined)}
        >
          {t("wb.next")}
        </Button>
      </div>
    </div>
  );
}
