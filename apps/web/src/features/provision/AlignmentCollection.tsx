import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Play } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { settingLabel } from "./AlignmentModel";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { executeHeaders } from "./ExecutionShared";
import type { Scope, Target, Words } from "./ExecutionShared";

export function AlignmentCollection({
  scope,
  cacheKey,
  batchID,
  targets,
  onClose,
  onSubmitted,
  w,
}: {
  scope: Scope;
  cacheKey: unknown[];
  batchID: string;
  targets: Target[];
  onClose: () => void;
  onSubmitted: () => void;
  w: Words;
}) {
  const [requestID] = useState(newPlanningID);
  const [credential, setCredential] = useState("");
  const [mode, setMode] = useState<"collect" | "preview" | "apply">("collect");
  const preview = targets[0]?.baseline?.collection_id;
  const [changes, setChanges] = useState<Record<string, number[]>>(() =>
    Object.fromEntries(
      targets.map((t) => [
        t.target_id,
        (t.baseline?.alignment_results ?? []).flatMap((r, i) =>
          r.status === "drift" ? [i] : [],
        ),
      ]),
    ),
  );
  const canApply =
    !!preview &&
    targets.every(
      (t) =>
        t.baseline?.alignment_mode === "preview" &&
        t.baseline.collection_id === preview &&
        t.baseline.alignment_results?.some((r) => r.status === "drift"),
    );
  const [username, setUsername] = useState("");
  const [port, setPort] = useState("22");
  const options = useQuery({
    queryKey: [...cacheKey, "ssh-options"],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const profiles = options.data?.profiles ?? [];
  const credentialRef =
    credential || (profiles.length === 1 ? profiles[0].credential_ref : "");
  const submit = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/batches/{batch_id}/baseline", {
          params: {
            path: { batch_id: batchID },
            header: executeHeaders(requestID),
          },
          body: {
            ...(mode === "preview"
              ? { preview_config: true }
              : mode === "apply"
                ? {
                    apply_preview_id: preview,
                    selected_changes: Object.fromEntries(
                      Object.entries(changes).filter(([, v]) => v.length),
                    ),
                  }
                : {}),
            target_ids: targets
              .filter((t) => mode !== "apply" || changes[t.target_id]?.length)
              .map((target) => target.target_id),
            credential_ref: credentialRef,
            username: username.trim(),
            port: Number(port),
          },
        })
        .then(unwrap),
    onSuccess: onSubmitted,
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !submit.isPending) onClose();
      }}
    >
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {w("配置操作", "Configuration operation")} · {targets.length}{" "}
            {w("台", "devices")}
          </DialogTitle>
          <DialogDescription>
            {w(
              "通过已验证的管理地址读取系统、驱动和硬件。所选设备共用一次执行配置，结果会逐台回到这里。",
              "Read system, driver and hardware data over the verified management addresses. The devices share one execution profile and receive individual results.",
            )}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            submit.mutate();
          }}
        >
          <div className="flex flex-wrap gap-2">
            {(
              [
                "collect",
                "preview",
                ...(canApply ? ["apply" as const] : []),
              ] as const
            ).map((k) => (
              <Button
                type="button"
                key={k}
                size="sm"
                variant={mode === k ? "secondary" : "outline"}
                aria-pressed={mode === k}
                onClick={() => setMode(k)}
              >
                {k === "collect"
                  ? w("仅采集", "Collect")
                  : k === "preview"
                    ? w("预览规划变更", "Preview planned changes")
                    : w("应用已预览变更", "Apply preview")}
              </Button>
            ))}
          </div>
          {mode === "preview" && (
            <div className="max-h-56 overflow-auto divide-y">
              {targets.map((t) => (
                <section key={t.target_id} className="py-2">
                  <strong>{t.display_name}</strong>
                  {t.approved_settings?.length ? (
                    t.approved_settings.map((v) => (
                      <div key={v.kind + v.name}>
                        {settingLabel(v, w).join(" · ")}
                      </div>
                    ))
                  ) : (
                    <p>
                      {w(
                        "此设备没有从 Kickoff 发布可实施参数。",
                        "No actionable settings were released for this device.",
                      )}
                    </p>
                  )}
                </section>
              ))}
            </div>
          )}
          {mode === "apply" && (
            <div className="max-h-48 overflow-auto rounded-md border p-3 text-sm">
              {targets.map((t) => (
                <div key={t.target_id}>
                  <strong>{t.display_name}</strong>
                  {t.baseline?.alignment_results?.map(
                    (r, i) =>
                      r.status === "drift" && (
                        <label className="block py-1" key={i}>
                          <input
                            type="checkbox"
                            checked={changes[t.target_id]?.includes(i) ?? false}
                            onChange={(e) =>
                              setChanges({
                                ...changes,
                                [t.target_id]: e.target.checked
                                  ? [...changes[t.target_id], i]
                                  : changes[t.target_id].filter((x) => x !== i),
                              })
                            }
                          />{" "}
                          <code className="whitespace-pre-wrap">
                            {r.command}
                          </code>
                        </label>
                      ),
                  )}
                </div>
              ))}
            </div>
          )}
          <div className="grid gap-2">
            <Label htmlFor="alignment-profile">
              {w("SSH 执行配置", "SSH execution profile")}
            </Label>
            <Select
              value={credentialRef || undefined}
              onValueChange={setCredential}
            >
              <SelectTrigger id="alignment-profile">
                <SelectValue
                  placeholder={
                    options.isPending
                      ? w("加载中…", "Loading…")
                      : w("选择执行配置", "Select profile")
                  }
                />
              </SelectTrigger>
              <SelectContent>
                {profiles.map((profile) => (
                  <SelectItem
                    key={profile.credential_ref}
                    value={profile.credential_ref}
                  >
                    {profile.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {options.isSuccess && !profiles.length && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "当前项目没有可用的 SSH 执行配置。",
                  "This project has no available SSH profile.",
                )}
              </p>
            )}
          </div>
          <div className="grid grid-cols-[1fr_7rem] gap-3">
            <div className="grid gap-2">
              <Label htmlFor="alignment-username">
                {w("SSH 用户", "SSH user")}
              </Label>
              <Input
                id="alignment-username"
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                required
                autoComplete="off"
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="alignment-port">{w("端口", "Port")}</Label>
              <Input
                id="alignment-port"
                type="number"
                min={1}
                max={65535}
                value={port}
                onChange={(event) => setPort(event.target.value)}
                required
              />
            </div>
          </div>
          <ErrorNotice error={options.error} retry={() => options.refetch()} />
          <ErrorNotice error={submit.error} />
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={submit.isPending}
              onClick={onClose}
            >
              {w("取消", "Cancel")}
            </Button>
            <Button
              type="submit"
              disabled={
                (mode === "preview" &&
                  targets.some((t) => !t.approved_settings?.length)) ||
                !credentialRef ||
                !username.trim() ||
                !port ||
                submit.isPending
              }
            >
              <Play />{" "}
              {mode === "collect"
                ? w("发起采集", "Start collection")
                : mode === "preview"
                  ? w("生成逐机预览", "Preview per device")
                  : w("确认实施并复采", "Apply and verify")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
