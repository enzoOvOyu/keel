import { useTranslation } from "react-i18next";
import { Link, useLocation, useSearchParams } from "@/routing";
import { ClipboardList, Terminal, ListChecks } from "lucide-react";
export function WorkbenchNavigation() {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const location = useLocation();
  const [params] = useSearchParams();
  const pages = [
    ["plan", en ? "Plan" : "方案编制", ClipboardList],
    ["commands", en ? "Commands & implementation" : "命令与实施", Terminal],
    ["results", en ? "Implementation results" : "实施结果", ListChecks],
  ] as const;
  return (
    <nav
      aria-label={en ? "Implementation workbench" : "实施工作台"}
      className="flex gap-1 rounded-lg bg-muted/50 p-1 sm:w-fit"
    >
      {pages.map(([key, label, Icon]) => {
        const query = new URLSearchParams(params);
        const current = location.pathname.endsWith("/" + key);
        query.delete("configuration_view");
        query.delete("config_tab");
        query.delete("tab");
        if (!current) {
          for (const param of [
            "changeset",
            "config_asset",
            "configuration_task",
          ])
            query.delete(param);
        }
        return (
          <Link
            key={key}
            to={`/fabric/workbench/${key}${query.size ? `?${query}` : ""}`}
            aria-current={current ? "page" : undefined}
            className={`inline-flex items-center gap-2 rounded-md px-4 py-2 text-sm font-medium transition-colors hover:bg-background/70 focus-visible:outline focus-visible:outline-ring ${location.pathname.endsWith("/" + key) ? "bg-background text-foreground shadow-sm" : "text-muted-foreground"}`}
          >
            <Icon className="size-4" />
            {label}
          </Link>
        );
      })}
    </nav>
  );
}
