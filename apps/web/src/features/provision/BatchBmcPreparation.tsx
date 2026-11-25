import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import type { S, Target, Words } from "./ExecutionShared";

type Bmc = NonNullable<Target["bmc"]>;
type Override = { endpoint?: string; expected_serial?: string };

export function BmcState({
  bmc,
  required,
  w,
}: {
  bmc?: Bmc;
  required?: boolean;
  w: Words;
}) {
  if (!bmc && !required) return null;
  const labels: Record<Bmc["state"], string> = {
    ready: w("带外已验证", "BMC verified"),
    unbound: w("未绑定带外", "BMC unbound"),
    credentials_required: w("待验证凭据", "BMC credentials needed"),
    unverified: w("带外待核验", "BMC unverified"),
  };
  return (
    <Badge variant={bmc?.state === "ready" ? "secondary" : "outline"}>
      {bmc?.state ? labels[bmc.state] : w("带外待准备", "BMC pending")}
    </Badge>
  );
}

const bmcChunkSize = 20;
type BmcInput = S["ProvisionInstallBmcPreparation"];

export async function prepareBmcBatch(
  batchID: string,
  { targets, credential }: BmcInput,
  onResult: (items: Bmc[]) => void,
) {
  for (let start = 0; start < targets.length; start += bmcChunkSize) {
    const receipt = unwrap(
      await api.POST("/provision/batches/{batch_id}/oob", {
        params: { path: { batch_id: batchID }, header: csrfHeaders() },
        body: {
          targets: targets.slice(start, start + bmcChunkSize),
          credential,
        },
      }),
    );
    onResult(receipt.items);
  }
}

export function BatchBmcPreparation({
  batchID,
  targets,
  plans,
  assetID,
  w,
  close,
  refresh,
}: {
  batchID: string;
  targets: Target[];
  plans?: Map<string, S["ProvisionPreflightTarget"]>;
  assetID?: string;
  w: Words;
  close: () => void;
  refresh: () => void;
}) {
  const [selected, setSelected] = useState(
    () =>
      new Set(
        assetID
          ? [assetID]
          : targets
              .filter(
                (target) =>
                  (target.bmc ?? plans?.get(target.asset_id)?.bmc)?.state !==
                  "ready",
              )
              .map((target) => target.asset_id),
      ),
  );
  const [outcomes, setOutcomes] = useState(new Map<string, Bmc>());
  const [overrides, setOverrides] = useState<Record<string, Override>>({});
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const prepare = useMutation({
    mutationFn: () =>
      prepareBmcBatch(
        batchID,
        {
          targets: Array.from(selected, (asset_id) => ({
            asset_id,
            endpoint: overrides[asset_id]?.endpoint?.trim() || undefined,
            expected_serial:
              overrides[asset_id]?.expected_serial?.trim() || undefined,
          })),
          credential:
            username.trim() && password
              ? { username: username.trim(), password }
              : undefined,
        },
        (items) => {
          setOutcomes(
            (old) =>
              new Map([
                ...old,
                ...items.map((item) => [item.asset_id, item] as const),
              ]),
          );
          setSelected((old) => {
            const next = new Set(old);
            for (const item of items) {
              if (item.state === "ready") next.delete(item.asset_id);
            }
            return next;
          });
        },
      ),
    onSettled: () => {
      setUsername("");
      setPassword("");
      refresh();
    },
  });
  const bmcFor = (target: Target) =>
    outcomes.get(target.asset_id) ??
    target.bmc ??
    plans?.get(target.asset_id)?.bmc;
  const available = targets.filter(
    (target) => bmcFor(target)?.state !== "ready",
  );
  const setOverride = (asset: string, key: keyof Override, value: string) =>
    setOverrides((old) => ({
      ...old,
      [asset]: { ...old[asset], [key]: value },
    }));
  const all =
    available.length > 0 &&
    available.every((target) => selected.has(target.asset_id));
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !prepare.isPending) close();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
        <SheetHeader className="border-b">
          <SheetTitle>{w("准备带外连接", "Prepare BMC access")}</SheetTitle>
          <SheetDescription>
            {w(
              "远程带外启动的目标需要验证此处的管理连接。通过现场启动的目标可直接核对 DHCP 和引导。",
              "Verify the management connection for targets started remotely through BMC. For on-site boot, proceed with DHCP and boot preparation.",
            )}
          </SheetDescription>
        </SheetHeader>
        <form
          className="space-y-4 px-4"
          onSubmit={(event) => {
            event.preventDefault();
            prepare.mutate();
          }}
        >
          <fieldset
            className="grid gap-3 rounded-lg border p-3 sm:grid-cols-2"
            disabled={prepare.isPending}
          >
            <legend className="px-1 text-sm font-medium">
              {w("共用 BMC 凭据（可选）", "Shared BMC credentials (optional)")}
            </legend>
            <div className="space-y-1.5">
              <Label htmlFor="prepare-bmc-username">
                {w("BMC 账户", "BMC account")}
              </Label>
              <Input
                id="prepare-bmc-username"
                autoComplete="off"
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                maxLength={200}
                required={!!password}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="prepare-bmc-password">
                {w("BMC 密码", "BMC password")}
              </Label>
              <Input
                id="prepare-bmc-password"
                type="password"
                autoComplete="new-password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                maxLength={512}
                required={!!username.trim()}
              />
            </div>
          </fieldset>
          <section
            className="overflow-hidden rounded-lg border"
            aria-label={w("本批装机目标", "Batch installation targets")}
          >
            <label className="flex items-center gap-3 border-b bg-muted/50 px-3 py-2 text-sm font-medium">
              <Checkbox
                checked={all || (selected.size ? "indeterminate" : false)}
                disabled={prepare.isPending || available.length === 0}
                onCheckedChange={(checked) =>
                  setSelected(
                    new Set(
                      checked ? available.map((target) => target.asset_id) : [],
                    ),
                  )
                }
              />
              {w("选择全部待准备目标", "Select all pending targets")}
              <span className="ml-auto tabular-nums text-muted-foreground">
                {selected.size} / {targets.length}
              </span>
            </label>
            <ul className="max-h-[46vh] divide-y overflow-auto">
              {targets.map((target) => {
                const id = target.asset_id;
                const result = bmcFor(target);
                const ready = result?.state === "ready";
                const chosen = selected.has(id);
                const plan = plans?.get(id);
                return (
                  <li key={id} className="space-y-2 px-3 py-2.5 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <Checkbox
                        aria-label={target.display_name}
                        checked={chosen}
                        disabled={prepare.isPending || ready}
                        onCheckedChange={(checked) =>
                          setSelected((old) => {
                            const next = new Set(old);
                            if (checked) next.add(id);
                            else next.delete(id);
                            return next;
                          })
                        }
                      />
                      <span className="mr-auto font-medium">
                        {target.display_name}
                      </span>
                      <BmcState bmc={result} required w={w} />
                    </div>
                    {(result?.endpoint || result?.message) && (
                      <div className="space-y-1 pl-6 text-xs text-muted-foreground">
                        {result.endpoint && (
                          <p className="break-all font-mono">
                            {result.endpoint}
                          </p>
                        )}
                        {result.message && <p>{result.message}</p>}
                      </div>
                    )}
                    {chosen && !ready && (
                      <details className="pl-6 text-xs text-muted-foreground">
                        <summary className="cursor-pointer">
                          {w("补充地址或身份", "Provide address or identity")}
                        </summary>
                        <div className="mt-2 grid gap-2 sm:grid-cols-2">
                          <div className="space-y-1.5">
                            <Label htmlFor={`prepare-bmc-endpoint-${id}`}>
                              {w("带外 HTTPS 地址", "BMC HTTPS endpoint")}
                            </Label>
                            <Input
                              id={`prepare-bmc-endpoint-${id}`}
                              type="url"
                              placeholder={result?.endpoint || "https://…"}
                              value={overrides[id]?.endpoint ?? ""}
                              onChange={(event) =>
                                setOverride(id, "endpoint", event.target.value)
                              }
                              disabled={prepare.isPending}
                              maxLength={512}
                            />
                          </div>
                          {!plan?.serial_number && (
                            <div className="space-y-1.5">
                              <Label htmlFor={`prepare-bmc-serial-${id}`}>
                                {w("已核实序列号", "Verified serial number")}
                              </Label>
                              <Input
                                id={`prepare-bmc-serial-${id}`}
                                value={overrides[id]?.expected_serial ?? ""}
                                onChange={(event) =>
                                  setOverride(
                                    id,
                                    "expected_serial",
                                    event.target.value,
                                  )
                                }
                                disabled={prepare.isPending}
                                maxLength={200}
                              />
                            </div>
                          )}
                        </div>
                      </details>
                    )}
                  </li>
                );
              })}
            </ul>
          </section>
          <ErrorNotice error={prepare.error} />
          <SheetFooter className="px-0">
            <Button
              type="button"
              variant="outline"
              onClick={close}
              disabled={prepare.isPending}
            >
              {w("关闭", "Close")}
            </Button>
            <Button
              type="submit"
              disabled={
                prepare.isPending ||
                selected.size === 0 ||
                !!username.trim() !== !!password
              }
            >
              {prepare.isPending
                ? w("正在核验设备…", "Verifying devices…")
                : w("核验并绑定", "Verify and bind")}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
