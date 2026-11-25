import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Confirm, ErrorNotice } from "../admin/common";
import {
  commandHeaders,
  hardwareLabel,
  hardwareRequestKey,
  useHardwareText,
  type FirmwarePackage,
  type HardwareScope,
  type OobDevice,
} from "./hardware-ui";

type UploadFields = Pick<
  components["schemas"]["ProvisionFirmwareUpload"],
  "component" | "version" | "source" | "minimum_bmc_version"
>;
type UploadFiles = { file: File; signature?: File; signing_certificate?: File };

function componentSelector(
  component: OobDevice["firmware"][number],
  inventory: OobDevice["firmware"],
) {
  const { software_id: id, name, uri } = component;
  const unique = (value: string) =>
    inventory.filter((item) =>
      [item.software_id, item.name, item.uri].includes(value),
    ).length === 1;
  if (id && unique(id)) return id;
  if (unique(name)) return name;
  return uri;
}

export function FirmwareLibrary({
  scope,
  targets,
  selected,
  onSelect,
}: {
  scope: HardwareScope;
  targets: string[];
  selected?: FirmwarePackage;
  onSelect: (item?: FirmwarePackage) => void;
}) {
  const text = useHardwareText();
  const cache = useQueryClient();
  const [open, setOpen] = useState(false);
  const [upload, setUpload] = useState(false);
  const [component, setComponent] = useState("");
  const [pendingUpload, setPendingUpload] = useState<string>();
  const [confirm, setConfirm] = useState<{
    item: FirmwarePackage;
    action: "approve" | "retire";
  }>();
  const lastUpload = useRef<{ fingerprint: string; key: string } | undefined>(
    undefined,
  );
  const canPlan = scope.permissions.includes("provision.hardware.plan");
  const canApprove = scope.permissions.includes("provision.hardware.approve");
  const referenceId = targets[0];
  const endpoint = useQuery({
    queryKey: [...scope.key, "oob", referenceId],
    enabled: open && upload && !!referenceId,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/oob", {
          signal,
          params: { path: { asset_id: referenceId } },
        })
        .then(unwrap),
  });
  const firstDevice = endpoint.data;
  const updatable = (firstDevice?.firmware ?? []).filter(
    (item) => item.updateable && !!item.version,
  );
  const parts = updatable.map((item) => ({
    choice: componentSelector(item, firstDevice?.firmware ?? []),
    name: item.name,
    version: item.version,
  }));
  const query = useInfiniteQuery({
    queryKey: [...scope.key, "packages"],
    enabled: open,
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
  const reload = () =>
    cache.invalidateQueries({ queryKey: [...scope.key, "packages"] });
  const finish = (item: FirmwarePackage) => {
    onSelect(item);
    setOpen(false);
  };
  const transfer = useMutation({
    mutationFn: ({
      fields,
      files,
    }: {
      fields: UploadFields;
      files: UploadFiles;
    }) => {
      const ids = [...targets].sort();
      const fingerprint = JSON.stringify([
        ids,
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
            asset_ids: ids,
            file: files.file.name,
            signature: files.signature?.name,
            signing_certificate: files.signing_certificate?.name,
          },
          bodySerializer: (body) => {
            const data = new FormData();
            for (const [field, value] of Object.entries(body)) {
              if (field === "asset_ids") {
                for (const id of ids) data.append("asset_ids", id);
              } else if (field in files) {
                const file = files[field as keyof UploadFiles];
                if (file) data.append(field, file);
              } else if (typeof value === "string" && value) {
                data.append(field, value);
              }
            }
            return data;
          },
        })
        .then(unwrap);
    },
    onSuccess: (value) => {
      setUpload(false);
      setPendingUpload(value.package_id);
      if (value.state === "approved") finish(value);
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
    onSuccess: (value) => {
      setConfirm(undefined);
      if (value.state === "approved" && targets.length && canPlan)
        finish(value);
      if (
        value.state === "retired" &&
        selected?.package_id === value.package_id
      )
        onSelect(undefined);
      return reload();
    },
  });
  const items = query.data?.pages.flatMap((page) => page.items) ?? [];
  const submitted = items.find((item) => item.package_id === pendingUpload);
  const packageLabel = (item: FirmwarePackage) =>
    [item.component, item.version, item.model].join(" · ");

  return (
    <div className="space-y-2">
      {selected && (
        <p className="break-words text-sm font-medium">
          {packageLabel(selected)}
        </p>
      )}
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setOpen(true);
          setUpload(false);
          transfer.reset();
        }}
      >
        <CircuitBoard />
        {targets.length
          ? selected
            ? text("更换固件", "Change firmware")
            : text("选择固件", "Choose firmware")
          : text("固件文件与审批", "Firmware files and approvals")}
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{text("固件文件", "Firmware files")}</SheetTitle>
            <SheetDescription>
              {targets.length
                ? text(
                    `已选 ${targets.length} 台设备`,
                    `${targets.length} selected devices`,
                  )
                : text(
                    "在升级工作区选择设备后可上传固件。",
                    "Select upgrade targets to upload a firmware file.",
                  )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4 px-4 pb-4">
            {canPlan && targets.length > 0 && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  setUpload(!upload);
                  setComponent("");
                  transfer.reset();
                }}
              >
                <Upload />
                {upload
                  ? text("返回固件列表", "Back to files")
                  : text("上传固件", "Upload firmware")}
              </Button>
            )}
            {upload ? (
              <>
                {endpoint.isPending && <Skeleton className="h-32" />}
                <ErrorNotice
                  error={endpoint.error}
                  retry={() => endpoint.refetch()}
                />
                {firstDevice &&
                firstDevice.binding_state === "bound" &&
                parts.length > 0 ? (
                  <form
                    className="space-y-4 rounded-xl border bg-card p-4"
                    onSubmit={(event) => {
                      event.preventDefault();
                      const data = new FormData(event.currentTarget);
                      const file = data.get("file");
                      const optionalFile = (name: string) => {
                        const item = data.get(name);
                        return item instanceof File && item.size
                          ? item
                          : undefined;
                      };
                      if (file instanceof File && file.size) {
                        transfer.mutate({
                          fields: {
                            component:
                              parts.length === 1 ? parts[0].choice : component,
                            version: String(data.get("version") ?? "").trim(),
                            source: String(data.get("source") ?? "").trim(),
                            minimum_bmc_version: String(
                              data.get("minimum_bmc_version") ?? "",
                            ).trim(),
                          },
                          files: {
                            file,
                            signature: optionalFile("signature"),
                            signing_certificate: optionalFile(
                              "signing_certificate",
                            ),
                          },
                        });
                      }
                    }}
                  >
                    <div className="space-y-1 text-sm">
                      <p className="font-medium">
                        {[
                          firstDevice.manufacturer,
                          firstDevice.model,
                          firstDevice.hardware_revision,
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                      </p>
                      {parts.length === 1 && (
                        <p className="text-muted-foreground">
                          {parts[0].name} · {parts[0].version}
                        </p>
                      )}
                    </div>
                    {parts.length > 1 && (
                      <Select value={component} onValueChange={setComponent}>
                        <SelectTrigger
                          aria-label={text("固件组件", "Firmware component")}
                        >
                          <SelectValue
                            placeholder={text(
                              "选择固件组件",
                              "Choose firmware component",
                            )}
                          />
                        </SelectTrigger>
                        <SelectContent>
                          {parts.map((part) => (
                            <SelectItem key={part.choice} value={part.choice}>
                              {part.name} · {part.version}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    )}
                    <Label>
                      {text("固件文件", "Firmware file")}
                      <Input name="file" required type="file" />
                    </Label>
                    <Label>
                      {text("目标版本", "Target version")}
                      <Input name="version" required maxLength={200} />
                    </Label>
                    <Label>
                      {text(
                        "厂商发布说明或链接",
                        "Vendor release notes or URL",
                      )}
                      <Input name="source" required maxLength={2000} />
                    </Label>
                    <details className="rounded-md border p-3">
                      <summary className="cursor-pointer text-sm font-medium">
                        {text("签名与依赖", "Signature and dependencies")}
                      </summary>
                      <div className="mt-3 grid gap-3">
                        <Label>
                          {text("最低 BMC 版本", "Minimum BMC version")}
                          <Input name="minimum_bmc_version" />
                        </Label>
                        <Label>
                          {text("分离签名文件", "Detached signature")}
                          <Input type="file" name="signature" />
                        </Label>
                        <Label>
                          {text(
                            "PEM 签名证书链",
                            "PEM signing certificate chain",
                          )}
                          <Input
                            type="file"
                            name="signing_certificate"
                            accept=".crt,.pem"
                          />
                        </Label>
                      </div>
                    </details>
                    <ErrorNotice error={transfer.error} />
                    <Button
                      disabled={
                        transfer.isPending || (parts.length > 1 && !component)
                      }
                    >
                      {text("上传并校验", "Upload and verify")}
                    </Button>
                  </form>
                ) : firstDevice ? (
                  <p
                    role="status"
                    className="rounded-lg border p-3 text-sm text-muted-foreground"
                  >
                    {text(
                      "首台设备暂无已验证的可升级组件。请在设备详情检查 BMC 和固件清单。",
                      "The first target has no verified updateable component. Check its BMC and firmware inventory.",
                    )}
                  </p>
                ) : null}
              </>
            ) : (
              <>
                <ErrorNotice
                  error={query.error}
                  retry={() => query.refetch()}
                />
                {query.isPending ? (
                  <Skeleton className="h-48" />
                ) : (
                  <div className="divide-y rounded-xl border bg-card">
                    {items.map((item) => (
                      <section
                        key={item.package_id}
                        className="flex flex-wrap items-center gap-3 p-3"
                      >
                        <div className="min-w-0 flex-1">
                          <h3 className="break-words text-sm font-medium">
                            {packageLabel(item)}
                          </h3>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {text("适用源版本", "Supported from")}{" "}
                            {item.supported_from.join(", ")} ·{" "}
                            {item.hardware_revision}
                          </p>
                        </div>
                        <Badge variant="outline">
                          {hardwareLabel(item.state, text)}
                        </Badge>
                        {item.signature_state === "verified" && (
                          <Badge variant="secondary">
                            {text("签名已验证", "Signature verified")}
                          </Badge>
                        )}
                        {item.state === "approved" &&
                          targets.length > 0 &&
                          canPlan && (
                            <Button size="sm" onClick={() => finish(item)}>
                              {text("选用", "Use this file")}
                            </Button>
                          )}
                        {canApprove && item.state !== "retired" && (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={
                              item.state === "awaiting_approval" &&
                              item.signature_state !== "verified" &&
                              pendingUpload === item.package_id
                            }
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
                      <p className="p-8 text-center text-sm text-muted-foreground">
                        {text("暂无可选固件文件。", "No firmware files yet.")}
                      </p>
                    )}
                  </div>
                )}
                {pendingUpload &&
                  (!submitted || submitted.state === "awaiting_approval") && (
                    <p role="status" className="text-sm text-muted-foreground">
                      {text(
                        "已上传。固件批准后可加入升级批次。",
                        "File uploaded. It can be added to an upgrade batch after approval.",
                      )}
                    </p>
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
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Confirm
        open={!!confirm}
        title={
          confirm?.action === "retire"
            ? text("停用固件", "Retire firmware")
            : text("批准固件", "Approve firmware")
        }
        description={
          confirm
            ? [
                packageLabel(confirm.item),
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
