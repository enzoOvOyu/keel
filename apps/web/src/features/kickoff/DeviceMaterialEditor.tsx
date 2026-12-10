import { useState, type RefObject } from "react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Plus, Trash2 } from "lucide-react";
import { Field } from "./InteractiveFields";
import { DemandConfigurationPicker } from "./DemandConfigurationPicker";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import type { PlanningInput } from "./InteractiveInputs";

type Material = components["schemas"]["KickoffPlanningMaterialDemand"];

export function DeviceMaterialEditor({
  type,
  value,
  change,
  onClose,
  trigger,
  disabled,
  w,
}: {
  type: Material["material_type"];
  value: PlanningInput;
  change: (value: PlanningInput) => void;
  onClose: () => void;
  trigger: RefObject<HTMLButtonElement | null>;
  disabled: boolean;
  w: (zh: string, en: string) => string;
}) {
  const [material, setMaterial] = useState<Partial<Material>>({
    material_type: type,
    quantity: 1,
  });
  const kindLabel = (kind: string) =>
    kind === "cable" ? w("线缆", "Cable") : w("光模块", "Optic");
  const inventory = value.material_demands ?? [];
  const editMaterial = (entry: Material) =>
    change({
      ...value,
      material_demands: inventory.map((row) =>
        row.model_revision_id === entry.model_revision_id ? entry : row,
      ),
    });
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent
        className="w-full overflow-y-auto px-5 sm:max-w-lg"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          trigger.current?.focus();
        }}
      >
        <SheetHeader className="px-0">
          <SheetTitle>
            {type === "cable"
              ? w("添加线缆", "Add cable")
              : w("添加光模块", "Add optic")}
          </SheetTitle>
          <SheetDescription>
            {w(
              "填写本期总需求，方案用量以外的余量自动计为备件。",
              "Enter total demand. Quantity beyond the plan’s usage becomes spares.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-4">
          {inventory
            .filter((entry) => entry.material_type === type)
            .map((entry) => (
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
          <DemandConfigurationPicker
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
                entries.set(material.model_revision_id!, material as Material);
                change({ ...value, material_demands: [...entries.values()] });
                onClose();
              }}
            >
              <Plus className="size-4" />
              {w("保存物料需求", "Save material demand")}
            </Button>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
