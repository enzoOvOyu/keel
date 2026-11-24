import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { CircuitBoard, Upload } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Confirm, DateValue, ErrorNotice } from "../admin/common";
import {
  commandHeaders,
  hardwareLabel,
  hardwareRequestKey,
  useHardwareText,
  type FirmwarePackage,
  type HardwareScope,
} from "./hardware-ui";

type UploadFields = Omit<
  components["schemas"]["ProvisionFirmwareUpload"],
  "file" | "signature" | "signing_certificate"
>;
const requiredFields = [
  "vendor",
  "model",
  "hardware_revision",
  "component",
  "version",
  "supported_from",
  "source",
  "sha256",
] as const;

export function FirmwareLibrary({ scope }: { scope: HardwareScope }) {
  const text = useHardwareText();
  const cache = useQueryClient();
  const [upload, setUpload] = useState(false);
  const [confirm, setConfirm] = useState<{
    item: FirmwarePackage;
    action: "approve" | "retire";
  }>();
  const lastUpload = useRef<{ fingerprint: string; key: string } | undefined>(
    undefined,
  );
  const canPlan = scope.permissions.includes("provision.hardware.plan");
  const canApprove = scope.permissions.includes("provision.hardware.approve");
  const query = useInfiniteQuery({
    queryKey: [...scope.key, "packages"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/firmware-packages", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor,
  });
  const reload = () => cache.invalidateQueries({ queryKey: scope.key });
  const transfer = useMutation({
    mutationFn: ({
      fields,
      files,
    }: {
      fields: UploadFields;
      files: { file: File; signature?: File; signing_certificate?: File };
    }) => {
      const fingerprint = JSON.stringify([
        fields,
        Object.values(files).map((file) => [
          file.name,
          file.size,
          file.lastModified,
        ]),
      ]);
      if (lastUpload.current?.fingerprint !== fingerprint)
        lastUpload.current = { fingerprint, key: hardwareRequestKey() };
      return api
        .POST("/provision/firmware-packages", {
          params: { header: commandHeaders(lastUpload.current.key) },
          body: {
            ...fields,
            file: files.file.name,
            signature: files.signature?.name,
            signing_certificate: files.signing_certificate?.name,
          },
          bodySerializer: (body) => {
            const data = new FormData();
            for (const [field, value] of Object.entries(body)) {
              if (field in files) {
                const file = files[field as keyof typeof files];
                if (file) data.append(field, file);
              } else if (value) data.append(field, value);
            }
            return data;
          },
        })
        .then(unwrap);
    },
    onSuccess: () => {
      setUpload(false);
      return reload();
    },
  });
  const change = useMutation({
    mutationFn: ({ item, action }: NonNullable<typeof confirm>) => {
      const params = {
        path: { package_id: item.package_id },
        header: csrfHeaders(),
      };
      return (
        action === "approve"
          ? api.POST("/provision/firmware-packages/{package_id}/approve", {
              params,
            })
          : api.POST("/provision/firmware-packages/{package_id}/retire", {
              params,
            })
      ).then(unwrap);
    },
    onSuccess: () => {
      setConfirm(undefined);
      return reload();
    },
  });
  const labels: Record<keyof UploadFields, string> = {
    vendor: text("厂商", "Vendor"),
    model: text("设备型号", "Device model"),
    hardware_revision: text("硬件修订", "Hardware revision"),
    component: text(
      "固件组件名称或 Software ID",
      "Component name or software ID",
    ),
    version: text("目标版本", "Target version"),
    supported_from: text(
      "允许的源版本（逗号分隔）",
      "Supported source versions (comma separated)",
    ),
    source: text("厂商来源凭据", "Vendor source evidence"),
    sha256: "SHA-256",
    minimum_bmc_version: text("最低 BMC 版本", "Minimum BMC version"),
    release_notes: text("版本说明", "Release notes"),
  };
  const items = query.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {text("登记固件包", "Registered firmware packages")}
        </h2>
        {canPlan && (
          <Button
            size="sm"
            variant={upload ? "outline" : "default"}
            onClick={() => setUpload((v) => !v)}
          >
            <Upload />
            {upload
              ? text("收起录入", "Close upload")
              : text("登记固件包", "Register package")}
          </Button>
        )}
      </div>
      {upload && canPlan && (
        <form
          className="grid items-start gap-4 rounded-xl border bg-card p-5 lg:grid-cols-3"
          onSubmit={(event) => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            const file = data.get("file");
            const fields = Object.fromEntries(
              [...requiredFields, "minimum_bmc_version", "release_notes"].map(
                (key) => [key, String(data.get(key) ?? "").trim()],
              ),
            ) as UploadFields;
            const optionalFile = (name: string) => {
              const item = data.get(name);
              return item instanceof File && item.size ? item : undefined;
            };
            if (file instanceof File && file.size)
              transfer.mutate({
                fields,
                files: {
                  file,
                  signature: optionalFile("signature"),
                  signing_certificate: optionalFile("signing_certificate"),
                },
              });
          }}
        >
          <Label>
            {text("固件工件", "Firmware artifact")}
            <Input name="file" required type="file" />
          </Label>
          {requiredFields.map((key) => (
            <Label key={key}>
              {labels[key]}
              <Input
                name={key}
                required
                pattern={key === "sha256" ? "[a-fA-F0-9]{64}" : undefined}
              />
            </Label>
          ))}
          {(["minimum_bmc_version", "release_notes"] as const).map((key) => (
            <Label key={key}>
              {labels[key]}
              <Input name={key} />
            </Label>
          ))}
          <details className="rounded-md border p-3 lg:col-span-3">
            <summary className="cursor-pointer text-sm font-medium">
              {text("厂商签名（如有）", "Vendor signature, if available")}
            </summary>
            <div className="mt-3 grid gap-3 lg:grid-cols-2">
              <Label>
                {text("分离签名文件", "Detached signature")}
                <Input type="file" name="signature" />
              </Label>
              <Label>
                {text("PEM 签名证书链", "PEM signing certificate chain")}
                <Input
                  type="file"
                  name="signing_certificate"
                  accept=".crt,.pem"
                />
              </Label>
            </div>
          </details>
          <div className="space-y-2 lg:col-span-3">
            <ErrorNotice error={transfer.error} />
            <Button disabled={transfer.isPending}>
              {text("上传并生成审核记录", "Upload for approval")}
            </Button>
          </div>
        </form>
      )}
      <ErrorNotice error={query.error} retry={() => query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-60" />
      ) : (
        <div className="divide-y rounded-xl border bg-card">
          {items.map((item) => (
            <section
              key={item.package_id}
              className="flex flex-wrap items-center gap-4 p-4"
            >
              <CircuitBoard className="size-5 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <h3 className="break-words text-sm font-medium">
                  {item.vendor} {item.model} · {item.component} · {item.version}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {text("适用源版本", "Supported from")}{" "}
                  {item.supported_from.join(", ")} · {item.hardware_revision} ·{" "}
                  <DateValue value={item.created_at} />
                </p>
              </div>
              {item.signature_state && (
                <Badge variant="secondary">
                  {item.signature_state === "verified"
                    ? text("签名已验证", "Signature verified")
                    : text("无签名", "Unsigned")}
                </Badge>
              )}
              <Badge variant="outline">{hardwareLabel(item.state, text)}</Badge>
              {canApprove && item.state !== "retired" && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    setConfirm({
                      item,
                      action:
                        item.state === "awaiting_approval"
                          ? "approve"
                          : "retire",
                    })
                  }
                >
                  {item.state === "awaiting_approval"
                    ? text("审批", "Approve")
                    : text("停用", "Retire")}
                </Button>
              )}
            </section>
          ))}
          {!items.length && (
            <p className="p-10 text-center text-sm text-muted-foreground">
              {text("还没有固件工件。", "No firmware artifacts yet.")}
            </p>
          )}
        </div>
      )}
      {query.hasNextPage && (
        <Button
          variant="outline"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          {text("加载更多", "Load more")}
        </Button>
      )}
      <Confirm
        open={!!confirm}
        title={
          confirm?.action === "retire"
            ? text("停用固件包", "Retire firmware")
            : text("批准固件包", "Approve firmware")
        }
        description={
          confirm
            ? [
                confirm.item.vendor,
                confirm.item.model,
                confirm.item.component,
                confirm.item.version,
                confirm.item.source,
                confirm.item.sha256,
              ].join(" · ")
            : ""
        }
        pending={change.isPending}
        error={change.error}
        onConfirm={() => confirm && change.mutate(confirm)}
        onClose={() => setConfirm(undefined)}
      />
    </div>
  );
}
