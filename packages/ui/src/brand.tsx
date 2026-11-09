import { Anchor } from "lucide-react";
import { cn } from "./lib/utils";
export function Brand({
  compact = false,
  dark = false,
}: {
  compact?: boolean;
  dark?: boolean;
}) {
  return (
    <div
      className={cn(
        "flex items-center gap-3",
        dark ? "text-white" : "text-foreground",
      )}
    >
      <span
        className={cn(
          "flex size-9 shrink-0 items-center justify-center rounded-xl border",
          dark
            ? "border-sidebar-border bg-sidebar-accent text-brand-highlight"
            : "border-border bg-primary text-primary-foreground",
        )}
      >
        <Anchor className="size-5" strokeWidth={1.7} />
      </span>
      {!compact && (
        <span className="text-xl font-semibold tracking-tight">
          Keel
          <span
            className={cn(
              "ml-1",
              dark ? "text-brand-highlight" : "text-primary",
            )}
          >
            .
          </span>
        </span>
      )}
    </div>
  );
}
