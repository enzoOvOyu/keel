import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@keel/ui/components/input";
import { Button } from "@keel/ui/components/button";
import {
  Search,
  ChevronLeft,
  ChevronRight,
  ChevronsUpDown,
} from "lucide-react";
import {
  Popover,
  PopoverTrigger,
  PopoverContent,
} from "@keel/ui/components/popover";
import {
  Command,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandItem,
} from "@keel/ui/components/command";
import { QueryState } from "./QueryShared";
import { useSubgraph, type useTopologySource, type S } from "./query";
export type QuerySource = ReturnType<typeof useTopologySource>;
export type ConnectionMember = S["TopologyConnectionMember"];
export function useEngineeringCopy() {
  const { i18n } = useTranslation();
  const chinese = i18n.resolvedLanguage?.startsWith("zh") ?? true;
  return (zh: string, en: string) => (chinese ? zh : en);
}
export function EngineeringSearch({
  value,
  onChange,
  label,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
}) {
  const [draft, setDraft] = useState(value);
  const change = useRef(onChange);
  change.current = onChange;
  useEffect(() => setDraft(value), [value]);
  useEffect(() => {
    if (draft === value) return;
    const timer = window.setTimeout(() => change.current(draft.trim()), 300);
    return () => window.clearTimeout(timer);
  }, [draft, value]);
  return (
    <div className="relative min-w-48 max-w-sm flex-1">
      <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
      <Input
        aria-label={label}
        placeholder={label}
        className="h-9 bg-surface pl-9"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
    </div>
  );
}
// Search and paginate registered assets; never derive device choices from a cable page.
export function EngineeringDevicePicker({
  source,
  selected,
  selectedName,
  onSelect,
}: {
  source: QuerySource;
  selected: string;
  selectedName?: string;
  onSelect: (id: string) => void;
}) {
  const c = useEngineeringCopy();
  const [open, setOpen] = useState(false),
    [input, setInput] = useState(""),
    [search, setSearch] = useState("");
  const [cursor, setCursor] = useState<string>();
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(input.trim());
      setCursor(undefined);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [input]);
  const devices = useSubgraph(
    source,
    { view: "assets", q: search || undefined, cursor, limit: 40 },
    open,
  );
  const options = (devices.data?.nodes ?? [])
    .filter((n) => n.asset.asset_type !== "rack")
    .map((n) => ({ id: n.asset.asset_id, label: n.asset.display_name }));
  const known = options.find((v) => v.id === selected)?.label ?? selectedName;
  const exact = useSubgraph(
    source,
    { view: "assets", root_id: selected || undefined, q: undefined, limit: 1 },
    !!selected && !known,
  );
  const label = known ?? exact.data?.nodes[0]?.asset.display_name;
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-label={c("设备", "Device")}
          className="h-9 w-48 justify-between font-normal"
        >
          <span className="truncate">
            {label || c("选择设备", "Select device")}
          </span>
          <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-80 p-0" align="start">
        <Command shouldFilter={false}>
          <CommandInput
            value={input}
            onValueChange={setInput}
            placeholder={c("查找设备 / SN", "Find device / SN")}
            aria-label={c("查找设备 / SN", "Find device / SN")}
          />
          <CommandList>
            <CommandEmpty>
              {devices.isFetching
                ? c("正在查找…", "Searching…")
                : c("没有匹配设备", "No matching devices")}
            </CommandEmpty>
            {options.map((option) => (
              <CommandItem
                key={option.id}
                value={option.id}
                onSelect={() => {
                  onSelect(option.id);
                  setOpen(false);
                }}
              >
                {option.label}
              </CommandItem>
            ))}
          </CommandList>
          {devices.error && <QueryState query={devices} />}
          <div className="flex items-center justify-end gap-2 border-t p-2">
            {cursor && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => setCursor(undefined)}
              >
                <ChevronLeft className="size-3" />
                {c("首页", "First")}
              </Button>
            )}
            {devices.data?.has_more && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setCursor(devices.data?.next_cursor ?? undefined)
                }
              >
                {c("更多设备", "More devices")}
                <ChevronRight className="size-3" />
              </Button>
            )}
          </div>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

export const endpointLabel = (member: ConnectionMember, side: "a" | "b") =>
  `${member[`asset_${side}`]?.display_name ?? "—"} / ${member[`endpoint_${side}`]?.name ?? "—"}`;
export const connectionLabel = (member: ConnectionMember) =>
  member.cable?.part_number ||
  (member.cable
    ? `Cable ${member.cable.cable_id.slice(0, 8)}`
    : member.connection.connection_id.slice(0, 8));
