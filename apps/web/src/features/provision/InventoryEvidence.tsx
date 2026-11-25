import "./i18n";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { useTranslation } from "react-i18next";
import type { S } from "./ExecutionShared";

const inventoryLabels: Record<string, string> = {
  gpu: "inventoryGPU",
  cpu: "inventoryCPU",
  dimm: "inventoryDIMM",
  memory: "inventoryDIMM",
  nic: "inventoryNIC",
  hca: "inventoryHCA",
  dpu: "inventoryDPU",
  nvme: "inventoryDisk",
  drive: "inventoryDisk",
  storage_drive: "inventoryDisk",
  storage: "inventoryDisk",
  storage_device: "inventoryDisk",
  storage_controller: "inventoryController",
  raid_controller: "inventoryController",
  storage_volume: "inventoryVolume",
  psu: "inventoryPSU",
  power_supply: "inventoryPSU",
  fan: "inventoryFan",
};

export function InventoryRows({
  inventory,
}: {
  inventory: S["ProvisionInventoryComponent"][];
}) {
  const { t, i18n } = useTranslation();
  const tr = (name: string) => t("provisionUI." + name);
  const number = new Intl.NumberFormat(i18n.language, {
    maximumFractionDigits: 2,
  });
  return (
    <div
      className="max-h-72 overflow-auto rounded-md border"
      role="region"
      aria-label={tr("collectedComponents")}
      tabIndex={0}
    >
      <Table>
        <TableHeader className="sticky top-0 z-10 bg-muted">
          <TableRow>
            <TableHead>{tr("inventoryComponent")}</TableHead>
            <TableHead>{tr("inventoryPosition")}</TableHead>
            <TableHead>{tr("inventorySource")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {inventory.map((item, index) => (
            <TableRow key={index}>
              <TableCell className="max-w-56 whitespace-normal break-words">
                <div className="font-medium">
                  {inventoryLabels[item.component_type]
                    ? tr(inventoryLabels[item.component_type])
                    : item.component_type}
                </div>
                {[item.vendor, item.model ?? item.part_number]
                  .filter(Boolean)
                  .join(" · ")}
                {item.capacity_bytes != null && (
                  <span className="block tabular-nums">
                    {number.format(item.capacity_bytes / 2 ** 30)} GiB
                  </span>
                )}
                {item.power_capacity_watts != null && (
                  <span className="block tabular-nums">
                    {tr("inventoryPowerCapacity")}{" "}
                    {number.format(item.power_capacity_watts)} W
                  </span>
                )}
              </TableCell>
              <TableCell className="max-w-60 whitespace-normal break-words">
                {[item.slot, item.pci_bdf, item.device]
                  .filter(Boolean)
                  .join(" · ")}
                <span className="block font-mono text-xs text-muted-foreground">
                  {[item.gpu_uuid, item.serial, item.ib_guid]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </TableCell>
              <TableCell className="max-w-56 whitespace-normal break-words text-muted-foreground">
                <div>{item.source}</div>
                {(item.status || item.health) && (
                  <div>
                    {[item.status, item.health].filter(Boolean).join(" · ")}
                  </div>
                )}
                {item.firmware_version && (
                  <div>
                    {tr("inventoryFirmware")} {item.firmware_version}
                  </div>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

export function InventoryEvidence({
  baseline,
  expectedGPUCount,
  full = false,
}: {
  baseline: S["ProvisionBaselineRecord"];
  expectedGPUCount?: number | null;
  full?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const tr = (name: string) => t("provisionUI." + name);
  const inventory = baseline.inventory ?? [];
  const coverage = baseline.gpu_inventory_state;
  const expected = baseline.expected_gpu_count ?? expectedGPUCount;
  const found = baseline.observed_gpu_count;
  const partialGPU =
    coverage === "not_collected"
      ? (baseline.inventory_coverage?.counts.gpu ?? 0)
      : 0;
  const groups = new Map(
    Object.entries(baseline.inventory_coverage?.counts ?? {}),
  );
  const partial =
    baseline.inventory_truncated || baseline.inventory_coverage?.truncated;
  if (!baseline.inventory_coverage)
    for (const component of inventory) {
      const key = component.component_type;
      groups.set(key, (groups.get(key) ?? 0) + 1);
    }
  if (found != null || partialGPU > 0) groups.delete("gpu");
  const label = (type: string) =>
    inventoryLabels[type] ? tr(inventoryLabels[type]) : type;
  if (!baseline.collected_at && !coverage && !inventory.length) return null;

  return (
    <section className="space-y-2 rounded-lg border bg-card p-3 text-sm">
      <h4 className="font-medium">{tr("hardwareInventory")}</h4>
      {(coverage || expected != null) && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-muted-foreground">GPU</span>
          {partialGPU > 0 ? (
            <Badge variant="outline">
              {i18n.language.startsWith("zh")
                ? `识别到 ${partialGPU} 张，盘点未完成`
                : `${partialGPU} identified; inventory incomplete`}
            </Badge>
          ) : (
            coverage && (
              <Badge variant="outline">{tr(`gpuInventory_${coverage}`)}</Badge>
            )
          )}
          {expected != null && coverage !== "not_applicable" && (
            <span>
              {tr("expectedGPU")}{" "}
              <strong className="tabular-nums">{expected}</strong>
            </span>
          )}
          {found != null && coverage !== "not_applicable" && (
            <span>
              {tr("observedGPU")}{" "}
              <strong className="tabular-nums">{found}</strong>
            </span>
          )}
        </div>
      )}
      {groups.size > 0 && (
        <ul
          className="flex flex-wrap gap-x-4 gap-y-1"
          aria-label={tr("collectedComponents")}
        >
          {Array.from(groups, ([type, count]) => (
            <li key={type} className="whitespace-nowrap text-muted-foreground">
              {label(type)}{" "}
              <strong className="tabular-nums text-foreground">{count}</strong>
            </li>
          ))}
        </ul>
      )}
      {partial && (
        <p className="text-muted-foreground">{tr("partialInventory")}</p>
      )}
      {!inventory.length &&
        !groups.size &&
        (full || baseline.inventory !== undefined) && (
          <p className="text-muted-foreground">{tr("noInventoryRows")}</p>
        )}
      {full && inventory.length > 0 && <InventoryRows inventory={inventory} />}
    </section>
  );
}
