import "./i18n";
import { Link, useLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import {
  ChevronRight,
  ClipboardCheck,
  Cpu,
  Gauge,
  HardDriveDownload,
  ListChecks,
  PackageCheck,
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
  ["overview", Gauge],
  ["preflight", ClipboardCheck],
  ["pxe", ListChecks],
  ["os-gpu", Cpu],
  ["handover", PackageCheck],
] as const;

export function ProvisionNavigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const context = useEngineering();
  if (!context.data?.permissions.includes("provision.read")) return null;
  const active =
    pathname.startsWith("/provision/") || pathname === "/provision";
  const title = t("provisionUI.title");
  const selected = (page: string) =>
    pathname === "/provision/" + page ||
    (page === "overview" && pathname === "/provision");
  const close = () => setOpenMobile(false);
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
            {provisionPages.map(([page, Icon]) => (
              <DropdownMenuItem key={page} asChild>
                <Link
                  to={"/provision/" + page}
                  onClick={close}
                  aria-current={selected(page) ? "page" : undefined}
                >
                  <Icon />
                  {t("provisionUI." + page)}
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
            {provisionPages.map(([page, Icon]) => (
              <SidebarMenuSubItem key={page}>
                <SidebarMenuSubButton asChild isActive={selected(page)}>
                  <Link
                    to={"/provision/" + page}
                    onClick={close}
                    aria-current={selected(page) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{t("provisionUI." + page)}</span>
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
