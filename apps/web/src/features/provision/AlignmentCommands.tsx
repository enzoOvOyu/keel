import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { settingLabel } from "./AlignmentModel";
import type { Target, Words } from "./ExecutionShared";

export function AlignmentCommands({
  target,
  mayExecute,
  reviewSelection,
  w,
}: {
  target: Target;
  mayExecute: boolean;
  reviewSelection: (keys: string[]) => void;
  w: Words;
}) {
  const [script, setScript] = useState(false);
  const source = useQuery({
    queryKey: ["provision", "alignment-source"],
    enabled: script,
    queryFn: ({ signal }) =>
      api.GET("/provision/alignment/script", { signal }).then(unwrap),
  });
  const advice = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/targets/{target_id}/command-assistance", {
          params: {
            path: { target_id: target.target_id },
            header: csrfHeaders(),
          },
        })
        .then(unwrap),
  });
  const results = target.baseline?.alignment_results ?? [];
  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">{w("服务器命令", "Server commands")}</h3>
        <div className="flex gap-2">
          {mayExecute &&
            target.baseline?.alignment_mode === "preview" &&
            results.some((r) => r.status === "drift" && r.command) && (
              <Button
                size="sm"
                variant="outline"
                disabled={advice.isPending}
                onClick={() => advice.mutate()}
              >
                {w("AI 编排命令", "AI command selection")}
              </Button>
            )}
          <Button
            size="sm"
            variant="outline"
            aria-pressed={script}
            onClick={() => setScript(!script)}
          >
            {script
              ? w("查看设备命令", "Target commands")
              : w("查看完整执行脚本", "Full execution script")}
          </Button>
        </div>
      </div>
      {!!advice.data?.recommendations.length && (
        <Button
          size="sm"
          onClick={() =>
            reviewSelection(
              advice.data!.recommendations.map((r) => r.setting_key),
            )
          }
        >
          {w("核对建议并选择实施命令", "Review suggested commands")}
        </Button>
      )}
      <ErrorNotice error={advice.error} />
      {advice.data?.recommendations.length === 0 && (
        <p role="status">
          {w(
            "AI 没有推荐可选命令，仍可核对本机预览。",
            "No commands recommended. Review the target preview below.",
          )}
        </p>
      )}
      {advice.data?.recommendations.map((item) => (
        <div
          key={item.setting_key}
          className="border-l-2 border-primary pl-3 text-sm"
        >
          <strong>{item.setting_key}</strong>
          <p>{item.reason}</p>
          <pre className="whitespace-pre-wrap">{item.command}</pre>
        </div>
      ))}
      {script ? (
        <>
          <ErrorNotice error={source.error} />
          <pre className="max-h-[55vh] overflow-auto rounded-md bg-muted p-4 text-xs">
            {source.data ?? w("正在读取脚本…", "Loading script…")}
          </pre>
        </>
      ) : (
        <>
          {!results.length && (
            <p className="text-sm text-muted-foreground">
              {w(
                "采集并预览后，这里显示按本机端口和软件版本生成的命令。",
                "Collect and preview to resolve commands for this host’s ports and package versions.",
              )}
            </p>
          )}
          {results.map((r) => (
            <article
              key={r.setting.kind + "/" + r.setting.name}
              className="space-y-1 border-b pb-3"
            >
              <h4 className="text-sm font-medium">
                {settingLabel(r.setting, w)[0]}
              </h4>
              {r.command && (
                <pre className="overflow-auto whitespace-pre-wrap rounded-md bg-muted p-3 text-xs">
                  {r.command}
                </pre>
              )}
              {r.detail && (
                <p className="text-sm text-muted-foreground">{r.detail}</p>
              )}
            </article>
          ))}
        </>
      )}
    </section>
  );
}
