import { useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Cable, FileSpreadsheet, Loader2, Plus, Trash2 } from "lucide-react";
import { Choice, Field } from "./InteractiveFields";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import { newPlanningID, planningHeaders } from "./interactive-api";
import type { PlanningInput } from "./InteractiveInputs";

type S = components["schemas"];
type Material = S["KickoffPlanningMaterialDemand"];
type Category = S["KickoffPlanningBOMRequest"]["category"];
type Row = S["KickoffPlanningBOMItem"];
type Words = (zh: string, en: string) => string;

const categories: Category[] = ["gpu", "cpu", "storage", "network"];

export function DeviceBOM({
  value,
  change,
  disabled,
  w,
}: {
  value: PlanningInput;
  change: (value: PlanningInput) => void;
  disabled?: boolean;
  w: Words;
}) {
  const [open, setOpen] = useState<"bom" | "material">();
  const [category, setCategory] = useState<Category>("gpu");
  const [rows, setRows] = useState<Row[]>([]);
  const [selected, setSelected] = useState<number>();
  const [material, setMaterial] = useState<Partial<Material>>({
    material_type: "cable",
    quantity: 1,
  });
  const file = useRef<HTMLInputElement>(null);
  const bomTrigger = useRef<HTMLButtonElement>(null);
  const materialTrigger = useRef<HTMLButtonElement>(null);
  const labels = {
    gpu: "GPU BOM",
    cpu: "CPU BOM",
    storage: w("存储 BOM", "Storage BOM"),
    network: w("网络 BOM", "Network BOM"),
  };
  const kindLabel = (kind: string) => {
    const labels: Record<string, string> = {
      cable: w("线缆", "Cable"),
      optic: w("光模块", "Optic"),
      server: w("服务器", "Server"),
      rack_scale_system: w("整柜系统", "Rack-scale system"),
      storage: w("存储设备", "Storage system"),
      switch: w("交换机", "Switch"),
    };
    return labels[kind] ?? kind;
  };
  const roles: Record<string, [string, string]> = {
    gpu_compute: ["GPU 计算", "GPU compute"],
    cpu_compute: ["CPU 计算", "CPU compute"],
    leaf: ["计算 Leaf", "Compute Leaf"],
    spine: ["计算 Spine", "Compute Spine"],
    super_spine: ["Super Spine", "Super Spine"],
    management_switch: ["带内交换机", "In-band switch"],
    management_server: ["管理服务器", "Management server"],
    storage_switch: ["存储交换机", "Storage switch"],
    storage_server: ["存储服务器", "Storage server"],
    storage_backend_switch: ["存储后端交换机", "Storage backend switch"],
    oob_switch: ["带外交换机", "OOB switch"],
    oob_aggregation: ["带外汇聚", "OOB aggregation"],
  };
  const upload = useMutation({
    mutationFn: async (input: { file: File; category: Category }) => {
      const form = new FormData();
      form.append("file", input.file);
      const response = await fetch("/api/v1/kickoff/interactive/resources", {
        method: "POST",
        credentials: "same-origin",
        headers: planningHeaders(),
        body: form,
      });
      const data = await response.json();
      if (!response.ok)
        throw Error(data.error?.message ?? data.message ?? response.statusText);
      const resource = data as S["KickoffPlanningUpload"];
      return unwrap(
        await api.POST("/kickoff/interactive/resources/bom", {
          params: { header: planningHeaders() },
          body: {
            source_document_id: resource.source_document_id,
            category: input.category,
          },
        }),
      );
    },
    onSuccess: (result) => setRows(result.items),
  });
  const apply = () => {
    const groups = new Map(
      value.device_groups.map((group) => [group.group_key, group]),
    );
    const demands = new Map(
      (value.material_demands ?? []).map((row) => [row.model_revision_id, row]),
    );
    const imported = new Map<string, Material>();
    for (const row of rows) {
      if (row.device?.model_revision_id && row.device.purpose)
        groups.set(row.device.group_key, row.device);
      if (row.material) {
        const prior = imported.get(row.material.model_revision_id);
        imported.set(row.material.model_revision_id, {
          ...row.material,
          quantity: row.material.quantity + (prior?.quantity ?? 0),
        });
      }
    }
    for (const [id, row] of imported) demands.set(id, row);
    if (
      groups.size > 200 ||
      demands.size > 200 ||
      [...imported.values()].some((row) => row.quantity > 100000)
    )
      return false;
    change({
      ...value,
      device_groups: [...groups.values()],
      material_demands: [...demands.values()],
      resource_source_ids: [
        ...new Set([
          ...(value.resource_source_ids ?? []),
          upload.data!.source_document_id,
        ]),
      ],
    });
    return true;
  };
  const [applyError, setApplyError] = useState(false);
  const eligible = rows.filter(
    (row) =>
      row.material || (row.device?.model_revision_id && row.device.purpose),
  ).length;
  const active = selected == null ? undefined : rows[selected];
  const editRow = (row: Row) =>
    setRows((current) =>
      current.map((item, index) => (index === selected ? row : item)),
    );
  const inventory = value.material_demands ?? [];
  const editMaterial = (entry: Material) =>
    change({
      ...value,
      material_demands: inventory.map((row) =>
        row.model_revision_id === entry.model_revision_id ? entry : row,
      ),
    });
  return (
    <div className="border-b px-4 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={disabled}
          ref={bomTrigger}
          onClick={() => setOpen("bom")}
        >
          <FileSpreadsheet className="size-4" />
          {w("识别客户 BOM", "Recognize customer BOM")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={disabled}
          ref={materialTrigger}
          onClick={() => setOpen("material")}
        >
          <Cable className="size-4" />
          {w("线缆与光模块需求", "Cable and optic demand")}
          {!!inventory.length && (
            <span className="tabular-nums text-muted-foreground">
              {inventory.length}
            </span>
          )}
        </Button>
      </div>
      <Sheet
        open={open === "bom"}
        onOpenChange={(isOpen) => {
          if (!isOpen) setOpen(undefined);
        }}
      >
        <SheetContent
          className="w-full overflow-y-auto px-5 sm:max-w-3xl"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            bomTrigger.current?.focus();
          }}
        >
          <SheetHeader className="px-0">
            <SheetTitle>{w("客户 BOM", "Customer BOM")}</SheetTitle>
            <SheetDescription>
              {w(
                "选择清单类型，上传 XLSX 或 CSV 后核对设备与物料。",
                "Select a list type and review equipment and materials from an XLSX or CSV.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4">
            <div
              className="flex flex-wrap gap-1"
              role="group"
              aria-label={w("清单类型", "BOM category")}
            >
              {categories.map((item) => (
                <Button
                  key={item}
                  type="button"
                  size="sm"
                  variant={category === item ? "default" : "outline"}
                  aria-pressed={category === item}
                  disabled={upload.isPending}
                  onClick={() => {
                    setCategory(item);
                    setRows([]);
                    setSelected(undefined);
                    setApplyError(false);
                    upload.reset();
                  }}
                >
                  {labels[item]}
                </Button>
              ))}
            </div>
            <input
              type="file"
              hidden
              ref={file}
              accept=".xlsx,.csv"
              onChange={(event) => {
                const input = event.currentTarget.files?.[0];
                event.currentTarget.value = "";
                if (input) {
                  setRows([]);
                  setSelected(undefined);
                  setApplyError(false);
                  upload.mutate({ file: input, category });
                }
              }}
            />
            <Button
              type="button"
              variant="outline"
              disabled={upload.isPending || disabled}
              onClick={() => file.current?.click()}
            >
              {upload.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <FileSpreadsheet className="size-4" />
              )}
              {upload.isPending
                ? w("正在识别", "Recognizing")
                : w("上传清单", "Upload BOM")}
            </Button>
            <ErrorNotice error={upload.error} />
            {!!rows.length && (
              <>
                <div className="text-sm" aria-live="polite">
                  {w(
                    `${eligible} 条可加入 · ${rows.length - eligible} 条待核对`,
                    `${eligible} ready · ${rows.length - eligible} to review`,
                  )}
                </div>
                <div className="max-h-72 overflow-auto rounded-md border">
                  <table className="w-full text-left text-sm">
                    <thead className="sticky top-0 bg-surface text-xs text-muted-foreground">
                      <tr>
                        <th scope="col" className="px-3 py-2">
                          {w("型号 / 料号", "Model / part")}
                        </th>
                        <th scope="col">{w("数量", "Qty")}</th>
                        <th scope="col">{w("匹配", "Match")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((row, index) => (
                        <tr
                          key={row.sheet + ":" + row.row}
                          className={
                            selected === index
                              ? "border-t bg-muted"
                              : "border-t"
                          }
                        >
                          <td className="px-3 py-2">
                            <Button
                              type="button"
                              variant="link"
                              className="h-auto whitespace-normal p-0 text-left"
                              onClick={() => setSelected(index)}
                            >
                              {row.model}
                            </Button>
                            <div className="text-xs text-muted-foreground">
                              {row.sheet} · {row.row}
                            </div>
                          </td>
                          <td className="tabular-nums">
                            {row.quantity || "—"}
                          </td>
                          <td className="py-2 pr-2">
                            {row.device && (
                              <div>
                                {kindLabel(row.device.asset_type)}
                                {row.device.role &&
                                  ` · ${roles[row.device.role] ? w(...roles[row.device.role]) : row.device.role}`}
                              </div>
                            )}
                            {row.material_type && (
                              <div>{kindLabel(row.material_type)}</div>
                            )}
                            <span className="text-xs text-muted-foreground">
                              {row.issue
                                ? w(
                                    ...([
                                      row.issue.split(" / ")[0] ?? row.issue,
                                      row.issue.split(" / ")[1] ?? row.issue,
                                    ] as const),
                                  )
                                : (row.material?.label ??
                                  row.device?.model_description)}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {active && active.quantity > 0 && (
                  <div
                    key={selected}
                    className="space-y-3 rounded-md border p-3"
                  >
                    <p className="text-sm font-medium">{active.model}</p>
                    {!active.device && !active.material_type && (
                      <Choice
                        label={w(
                          "设备或物料类型",
                          "Equipment or material type",
                        )}
                        value=""
                        options={[
                          ["", w("请选择", "Select type")],
                          ...[
                            "server",
                            "switch",
                            "storage",
                            "rack_scale_system",
                            "cable",
                            "optic",
                          ].map((kind): [string, string] => [
                            kind,
                            kindLabel(kind),
                          ]),
                        ]}
                        onChange={(kind) => {
                          if (!kind) return;
                          const issue = w(
                            "请选择型号配置",
                            "Select a configuration",
                          );
                          if (kind === "cable" || kind === "optic") {
                            editRow({ ...active, material_type: kind, issue });
                            return;
                          }
                          const purpose =
                            kind === "storage"
                              ? "storage"
                              : kind === "rack_scale_system"
                                ? "compute"
                                : "";
                          editRow({
                            ...active,
                            issue,
                            device: {
                              group_key: `${category.toUpperCase()}-${active.row}-${newPlanningID().slice(0, 8)}`,
                              asset_type: kind,
                              model_description: active.model,
                              purpose,
                              quantity: active.quantity,
                            },
                          });
                        }}
                      />
                    )}
                    {active.device && !active.device.purpose && (
                      <Choice
                        label={w("设备角色", "Equipment role")}
                        value={active.device.role ?? ""}
                        options={[
                          ["", w("请选择", "Select role")],
                          ...Object.entries(roles)
                            .filter(([role]) =>
                              active.device?.asset_type === "switch"
                                ? ["leaf", "spine", "super_spine"].includes(
                                    role,
                                  ) ||
                                  role.includes("switch") ||
                                  role === "oob_aggregation"
                                : role.endsWith("_server") ||
                                  role.endsWith("_compute"),
                            )
                            .map(([role, name]): [string, string] => [
                              role,
                              w(...name),
                            ]),
                        ]}
                        onChange={(role) => {
                          if (!role) return;
                          const purpose =
                            role === "cpu_compute"
                              ? "cpu_compute"
                              : role.startsWith("management")
                                ? "management"
                                : role.startsWith("storage_backend")
                                  ? "storage_backend"
                                  : role.startsWith("storage")
                                    ? "storage"
                                    : role.startsWith("oob")
                                      ? "oob"
                                      : "compute";
                          editRow({
                            ...active,
                            device: { ...active.device!, role, purpose },
                            issue: active.device!.model_revision_id
                              ? undefined
                              : w("请选择型号配置", "Select a configuration"),
                          });
                        }}
                      />
                    )}
                    {(active.device || active.material_type) && (
                      <ModelConfigurationPicker
                        modelType={
                          active.device?.asset_type ?? active.material_type!
                        }
                        initialSearch={active.model}
                        value={
                          active.device?.model_revision_id ??
                          active.material?.model_revision_id ??
                          ""
                        }
                        onChange={() => {}}
                        onSelect={(id, label, configuration) => {
                          if (active.device) {
                            const platform =
                              configuration?.specification.infrastructure
                                ?.compute_platform;
                            editRow({
                              ...active,
                              issue: active.device.purpose
                                ? undefined
                                : w(
                                    "请选择设备用途",
                                    "Select the equipment role",
                                  ),
                              device: {
                                ...active.device,
                                model_revision_id: id,
                                model_description: label,
                                platform:
                                  active.device.purpose === "compute"
                                    ? platform
                                    : undefined,
                              },
                            });
                          } else if (active.material_type) {
                            editRow({
                              ...active,
                              issue: undefined,
                              material: {
                                model_revision_id: id,
                                material_type: active.material_type,
                                quantity: active.quantity,
                                label,
                              },
                            });
                          }
                        }}
                      />
                    )}
                  </div>
                )}
                {applyError && (
                  <p role="alert" className="text-sm text-destructive">
                    {w(
                      "设备组和物料分别最多 200 项，单一 SKU 最多 100,000 件。",
                      "Up to 200 groups and material lines, and 100,000 units per SKU.",
                    )}
                  </p>
                )}
                <div className="flex justify-end">
                  <Button
                    type="button"
                    disabled={!eligible || disabled}
                    onClick={() => {
                      if (apply()) {
                        setApplyError(false);
                        if (eligible === rows.length) {
                          setRows([]);
                          setOpen(undefined);
                        }
                      } else setApplyError(true);
                    }}
                  >
                    {w(
                      `加入 ${eligible} 条已匹配需求`,
                      `Apply ${eligible} matched lines`,
                    )}
                  </Button>
                </div>
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Sheet
        open={open === "material"}
        onOpenChange={(isOpen) => {
          if (!isOpen) setOpen(undefined);
        }}
      >
        <SheetContent
          className="w-full overflow-y-auto px-5 sm:max-w-lg"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            materialTrigger.current?.focus();
          }}
        >
          <SheetHeader className="px-0">
            <SheetTitle>
              {w("线缆与光模块需求", "Cable and optic demand")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "按型号及规格填写本期总需求。方案用量以外的余量自动进入备件规划。",
                "Enter total demand per SKU. Quantity beyond the selected design’s usage becomes planned spares.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4">
            {inventory.map((entry) => (
              <div
                key={entry.model_revision_id}
                className="grid grid-cols-[1fr_100px_auto] items-center gap-3 border-b pb-2 text-sm"
              >
                <div>
                  <div className="font-medium">
                    {entry.label ?? entry.model_revision_id}
                  </div>
                  <span className="text-xs text-muted-foreground">
                    {kindLabel(entry.material_type)}
                  </span>
                </div>
                <Input
                  type="number"
                  min={1}
                  max={100000}
                  aria-label={w("需求数量", "Demand quantity")}
                  disabled={disabled}
                  value={entry.quantity}
                  onChange={(e) => {
                    const n = e.currentTarget.valueAsNumber;
                    if (Number.isInteger(n) && n > 0 && n <= 100000)
                      editMaterial({ ...entry, quantity: n });
                  }}
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  disabled={disabled}
                  aria-label={w("删除物料", "Remove material")}
                  onClick={() =>
                    change({
                      ...value,
                      material_demands: inventory.filter(
                        (row) =>
                          row.model_revision_id !== entry.model_revision_id,
                      ),
                    })
                  }
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
            ))}
            <Choice
              label={w("物料类型", "Material type")}
              value={material.material_type ?? "cable"}
              options={[
                ["cable", kindLabel("cable")],
                ["optic", kindLabel("optic")],
              ]}
              onChange={(type) =>
                setMaterial({
                  material_type: type as Material["material_type"],
                  quantity: 1,
                })
              }
            />
            <ModelConfigurationPicker
              key={material.material_type}
              modelType={material.material_type ?? "cable"}
              value={material.model_revision_id ?? ""}
              onChange={() => {}}
              onSelect={(id, label) =>
                setMaterial({ ...material, model_revision_id: id, label })
              }
            />
            <Field label={w("需求数量", "Demand quantity")}>
              <Input
                type="number"
                min={1}
                max={100000}
                value={material.quantity ?? ""}
                onChange={(e) =>
                  setMaterial({
                    ...material,
                    quantity: e.currentTarget.valueAsNumber || undefined,
                  })
                }
              />
            </Field>
            <div className="flex justify-end">
              <Button
                type="button"
                disabled={
                  disabled ||
                  !material.model_revision_id ||
                  !Number.isInteger(material.quantity) ||
                  material.quantity! < 1 ||
                  material.quantity! > 100000 ||
                  (inventory.length >= 200 &&
                    !inventory.some(
                      (row) =>
                        row.model_revision_id === material.model_revision_id,
                    ))
                }
                onClick={() => {
                  const entries = new Map(
                    inventory.map((row) => [row.model_revision_id, row]),
                  );
                  entries.set(
                    material.model_revision_id!,
                    material as Material,
                  );
                  change({ ...value, material_demands: [...entries.values()] });
                  setMaterial({
                    material_type: material.material_type,
                    quantity: 1,
                  });
                }}
              >
                <Plus className="size-4" />
                {w("保存物料需求", "Save material demand")}
              </Button>
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
