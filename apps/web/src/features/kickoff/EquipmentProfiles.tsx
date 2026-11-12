import { useState } from "react";
import { ChevronDown, Cpu } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuCheckboxItem,
  DropdownMenuLabel,
} from "@keel/ui/components/dropdown-menu";

const profiles = ["h100", "h200", "b200", "b300", "gb200", "gb300"] as const;
export type EquipmentProfile = (typeof profiles)[number];

function readProfiles(storageKey: string): EquipmentProfile[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) || "[]");
    return Array.isArray(saved)
      ? profiles.filter((profile) => saved.includes(profile))
      : [];
  } catch {
    return [];
  }
}

export function useEquipmentProfiles(project: string) {
  const storageKey = `keel:kickoff:equipment-profiles:${project}`;
  const [draft, setDraft] = useState(() => ({
    storageKey,
    value: readProfiles(storageKey),
  }));
  let current = draft;
  if (draft.storageKey !== storageKey) {
    current = { storageKey, value: readProfiles(storageKey) };
    setDraft(current);
  }
  const change = (next: EquipmentProfile[]) => {
    setDraft({ storageKey, value: next });
    try {
      localStorage.setItem(storageKey, JSON.stringify(next));
    } catch {
      // 浏览器禁止存储时，当前页面仍可选择并正常导入。
    }
  };
  return [current.value, change] as const;
}

export function EquipmentProfiles({
  value,
  onChange,
  disabled,
}: {
  value: EquipmentProfile[];
  onChange: (value: EquipmentProfile[]) => void;
  disabled?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-sm font-medium">
          {w("GPU 方案参考", "GPU recognition context")}{" "}
          <span className="font-normal text-muted-foreground">
            {w("（可选）", "(optional)")}
          </span>
        </span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="outline" size="sm" disabled={disabled}>
              <Cpu className="size-4" />
              {value.length
                ? value
                    .slice(0, 2)
                    .map((p) => p.toUpperCase())
                    .join(" · ") +
                  (value.length > 2 ? ` +${value.length - 2}` : "")
                : w("自动识别 · 可多选", "Automatic · select multiple")}
              <ChevronDown className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-56">
            <DropdownMenuLabel>
              {w(
                "混合项目可选择多个系列",
                "Select multiple for mixed projects",
              )}
            </DropdownMenuLabel>
            {profiles.map((profile) => (
              <DropdownMenuCheckboxItem
                key={profile}
                checked={value.includes(profile)}
                onSelect={(event) => event.preventDefault()}
                onCheckedChange={(checked) =>
                  onChange(
                    checked
                      ? [...value, profile]
                      : value.filter((p) => p !== profile),
                  )
                }
              >
                NVIDIA {profile.toUpperCase()}
              </DropdownMenuCheckboxItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <p className="text-xs leading-5 text-muted-foreground">
        {w(
          "作为本次及后续新导入的识别参考，来源明确字段优先。GPU 系列不等于 DGX / HGX / OEM 整机型号；留空也可正常导入。",
          "Used as context for this and future new imports; explicit source fields take precedence. A GPU series does not identify a DGX / HGX / OEM system model. You can leave this empty.",
        )}
      </p>
    </div>
  );
}
