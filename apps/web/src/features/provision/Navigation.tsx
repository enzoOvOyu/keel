import "./i18n";
import { Link, useLocation, useWorkspaceLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import {
  ChevronRight,
  CircuitBoard,
  Cpu,
  HardDriveDownload,
  ListChecks,
} from "lucide-react";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@keel/ui/components/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import {
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@keel/ui/components/sidebar";
import { useEngineering } from "../project/context";

export const provisionPages = [
  ["pxe", ListChecks],
  ["workbench", Cpu],
  ["hardware", CircuitBoard],
] as const;

export function ProvisionNavigation() {
  const { t, i18n } = useTranslation();
  const { pathname } = useLocation();
  const { projectId } = useWorkspaceLocation();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const context = useEngineering();
  if (projectId && !context.data?.permissions.includes("provision.read"))
    return null;
  const active =
    pathname.startsWith("/provision/") || pathname === "/provision";
  const title = t("provisionUI.title");
  const selected = (page: string) =>
    pathname === "/provision/" + page ||
    pathname.startsWith("/provision/" + page + "/") ||
    (page === "pxe" && pathname === "/provision");
  const close = () => setOpenMobile(false);
  const pages = provisionPages.filter(
    ([page]) =>
      !projectId ||
      page !== "hardware" ||
      context.data?.permissions.includes("provision.oob.read"),
  );
  const label = (page: string) =>
    page === "hardware"
      ? i18n.language.startsWith("zh")
        ? "硬件管理"
        : "Hardware management"
      : t("provisionUI." + page);
  if (state === "collapsed" && !isMobile) {
    return (
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              tooltip={title}
              aria-label={title}
              isActive={active}
            >
              <HardDriveDownload />
              <span>{title}</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start">
            {pages.map(([page, Icon]) => (
              <DropdownMenuItem key={page} asChild>
                <Link
                  to={
                    "/provision/" +
                    (page === "workbench" ? "workbench/plan" : page)
                  }
                  onClick={close}
                  aria-current={selected(page) ? "page" : undefined}
                >
                  <Icon />
                  {label(page)}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    );
  }
  return (
    <Collapsible
      key={String(active)}
      defaultOpen={active}
      asChild
      className="group/provision"
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton tooltip={title} isActive={active}>
            <HardDriveDownload />
            <span>{title}</span>
            <ChevronRight className="ml-auto size-4 transition-transform group-data-[state=open]/provision:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {pages.map(([page, Icon]) => (
              <SidebarMenuSubItem key={page}>
                <SidebarMenuSubButton asChild isActive={selected(page)}>
                  <Link
                    to={
                      "/provision/" +
                      (page === "workbench" ? "workbench/plan" : page)
                    }
                    onClick={close}
                    aria-current={selected(page) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{label(page)}</span>
                  </Link>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
      </SidebarMenuItem>
    </Collapsible>
  );
}
