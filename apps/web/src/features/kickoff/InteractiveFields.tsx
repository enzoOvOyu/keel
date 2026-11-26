import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Button } from "@keel/ui/components/button";
import { Check } from "lucide-react";

export function PlanningChoices<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: readonly (readonly [T, string])[];
  onChange: (value: T) => void;
}) {
  return (
    <div className="space-y-2" role="group" aria-label={label}>
      <div className="text-xs font-medium text-muted-foreground">{label}</div>
      <div className="flex flex-wrap gap-2">
        {options.map(([option, text]) => {
          const selected = value === option;
          return (
            <Button
              key={option}
              type="button"
              variant="outline"
              size="sm"
              aria-pressed={selected}
              className="h-auto min-h-9 whitespace-normal px-2.5 py-1.5 text-left aria-pressed:border-primary/50 aria-pressed:bg-primary/10 aria-pressed:text-foreground"
              onClick={() => {
                if (!selected) onChange(option);
              }}
            >
              <Check
                className={selected ? "text-primary" : "invisible"}
                aria-hidden="true"
              />
              {text}
            </Button>
          );
        })}
      </div>
    </div>
  );
}
export function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <label className="grid gap-1.5 text-xs font-medium text-muted-foreground">
      {label}
      {children}
    </label>
  );
}
export function Choice({
  value,
  onChange,
  options,
  label,
  disabled = false,
}: {
  value: string;
  onChange: (v: string) => void;
  options: [string, string][];
  label: string;
  disabled?: boolean;
}) {
  return (
    <Select
      disabled={disabled}
      value={value || "_"}
      onValueChange={(v) => onChange(v === "_" ? "" : v)}
    >
      <SelectTrigger aria-label={label}>
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {options.map(([v, l]) => (
          <SelectItem key={v} value={v || "_"}>
            {l}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
