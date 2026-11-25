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
            target_ids: targets.map((target) => target.target_id),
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
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {w("批量采集实际配置", "Collect installed configuration")} ·{" "}
            {targets.length} {w("台", "devices")}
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
                !credentialRef || !username.trim() || !port || submit.isPending
              }
            >
              <Play /> {w("发起采集", "Start collection")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
