import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Field } from "../admin/common";
export function ParameterBindings({
  value,
  inputIds,
  inLoop,
  disabled,
  onApply,
}: {
  value: unknown;
  inputIds: string[];
  inLoop: boolean;
  disabled: boolean;
  onApply: (value: unknown) => void;
}) {
  const { t } = useTranslation();
  const encoded = JSON.stringify(value ?? {});
  const [rows, setRows] = useState<{ name: string; value: string }[]>([]);
  const [error, setError] = useState(false);
  useEffect(() => {
    try {
      const v = JSON.parse(encoded);
      setRows(
        Object.entries(v).map(([name, value]) => ({
          name,
          value: String(value),
        })),
      );
      setError(false);
    } catch {
      setRows([]);
    }
  }, [encoded]);
  if (
    value &&
    (typeof value !== "object" ||
      Array.isArray(value) ||
      Object.values(value).some((v) => typeof v !== "string"))
  )
    return (
      <p className="text-xs text-muted-foreground">{t("wb.advancedTrigger")}</p>
    );
  return (
    <div className="space-y-3">
      <p className="text-xs leading-5 text-muted-foreground">
        {t("wb.parameterGuide")}
      </p>
      {rows.map((row, i) => (
        <div key={i} className="space-y-2 rounded-md border p-2">
          <Field label={t("wb.envName")}>
            <Input
              value={row.name}
              disabled={disabled}
              onChange={(e) =>
                setRows(
                  rows.map((r, j) =>
                    j === i ? { ...r, name: e.target.value } : r,
                  ),
                )
              }
            />
          </Field>
          <Field label={t("wb.envValue")}>
            <Input
              value={row.value}
              disabled={disabled}
              onChange={(e) =>
                setRows(
                  rows.map((r, j) =>
                    j === i ? { ...r, value: e.target.value } : r,
                  ),
                )
              }
            />
          </Field>
          <div className="flex flex-wrap gap-2">
            {(inputIds.length > 0 || inLoop) && (
              <Select
                value=""
                disabled={disabled}
                onValueChange={(v) =>
                  setRows(
                    rows.map((r, j) => (j === i ? { ...r, value: v } : r)),
                  )
                }
              >
                <SelectTrigger aria-label={t("wb.referenceInput")}>
                  <SelectValue placeholder={t("wb.referenceInput")} />
                </SelectTrigger>
                <SelectContent>
                  {inputIds.map((id) => (
                    <SelectItem key={id} value={`{{ inputs['${id}'] }}`}>
                      {id}
                    </SelectItem>
                  ))}
                  {inLoop && (
                    <SelectItem value="{{ item.value }}">
                      {t("wb.loopItem")}
                    </SelectItem>
                  )}
                </SelectContent>
              </Select>
            )}
            <Button
              variant="ghost"
              size="sm"
              disabled={disabled}
              onClick={() => setRows(rows.filter((_, j) => j !== i))}
            >
              {t("wb.deleteRow")}
            </Button>
          </div>
        </div>
      ))}
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {t("wb.invalidEnv")}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={disabled}
          onClick={() => setRows([...rows, { name: "", value: "" }])}
        >
          {t("wb.addEnv")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={disabled}
          onClick={() => {
            if (
              rows.some((r) => !/^[_a-zA-Z][_a-zA-Z0-9]*$/.test(r.name)) ||
              new Set(rows.map((r) => r.name)).size !== rows.length
            ) {
              setError(true);
              return;
            }
            setError(false);
            onApply(
              rows.length
                ? Object.fromEntries(rows.map((r) => [r.name, r.value]))
                : undefined,
            );
          }}
        >
          {t("wb.applyEnv")}
        </Button>
      </div>
    </div>
  );
}
