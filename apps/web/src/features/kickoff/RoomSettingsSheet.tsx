import type { ReactNode } from "react";
import type { LucideIcon } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@keel/ui/components/sheet";

export function RoomSettingsSheet({
  icon: Icon,
  title,
  summary,
  action,
  description,
  children,
  disabled,
  open,
  onOpenChange,
  wide,
  triggerId,
}: {
  icon: LucideIcon;
  title: string;
  summary: ReactNode;
  action: string;
  description: string;
  children: ReactNode;
  disabled?: boolean;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  wide?: boolean;
  triggerId?: string;
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <div className="flex items-center justify-between gap-3 py-3 text-sm">
        <div className="flex min-w-0 items-start gap-3">
          <Icon
            className="mt-0.5 size-4 shrink-0 text-primary"
            aria-hidden="true"
          />
          <div className="min-w-0">
            <div className="font-medium">{title}</div>
            <div className="mt-0.5 break-words text-xs text-muted-foreground">
              {summary}
            </div>
          </div>
        </div>
        <SheetTrigger asChild>
          <Button
            id={triggerId}
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled}
          >
            {action}
          </Button>
        </SheetTrigger>
      </div>
      <SheetContent
        className={
          wide
            ? "w-full overflow-y-auto sm:max-w-4xl"
            : "w-full overflow-y-auto sm:max-w-lg"
        }
      >
        <SheetHeader className="border-b px-5 pr-12">
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription>{description}</SheetDescription>
        </SheetHeader>
        <div className="px-5 pb-5">{children}</div>
      </SheetContent>
    </Sheet>
  );
}
