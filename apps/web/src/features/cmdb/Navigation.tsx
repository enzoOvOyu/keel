import "./workspace-i18n";
import { Link, useLocation } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  Box,
  ChevronRight,
  LayoutDashboard,
  List,
  Library,
  GitBranch,
} from "lucide-react";
import {
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarMenuSub,
  SidebarMenuSubItem,
  SidebarMenuSubButton,
  useSidebar,
} from "@keel/ui/components/sidebar";
import {
  Collapsible,
  CollapsibleTrigger,
  CollapsibleContent,
} from "@keel/ui/components/collapsible";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
} from "@keel/ui/components/dropdown-menu";
export const cmdbPages = [
  ["overview", "/cmdb/overview", LayoutDashboard],
  ["assets", "/cmdb/assets", List],
  ["models", "/cmdb/models", Library],
  ["relationships", "/cmdb/relationships", GitBranch],
] as const;
export function CMDBNavigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const active = pathname === "/cmdb" || pathname.startsWith("/cmdb/");
  const selected = (path: string) =>
    pathname === path || pathname.startsWith(path + "/");
  const close = () => setOpenMobile(false);
  if (state === "collapsed" && !isMobile)
    return (
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              tooltip={t("cmw.moduleStage")}
              isActive={active}
              aria-label="CMDB"
            >
              <Box />
              <span>CMDB</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start" className="min-w-48">
            <DropdownMenuLabel>CMDB</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {cmdbPages.map(([key, path, Icon]) => (
              <DropdownMenuItem key={path} asChild>
                <Link
                  to={path}
                  aria-current={selected(path) ? "page" : undefined}
                  onClick={close}
                >
                  <Icon />
                  {t("cmw." + key)}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    );
  return (
    <Collapsible
      key={active ? "active" : "outside"}
      defaultOpen={active}
      asChild
      className="group/cmdb"
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton
            isActive={active}
            tooltip={t("cmw.moduleStage")}
            aria-label="CMDB"
          >
            <Box />
            <span>CMDB</span>
            <ChevronRight className="ml-auto size-4 transition-transform group-data-[state=open]/cmdb:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {cmdbPages.map(([key, path, Icon]) => (
              <SidebarMenuSubItem key={path}>
                <SidebarMenuSubButton asChild isActive={selected(path)}>
                  <Link
                    to={path}
                    onClick={close}
                    aria-current={selected(path) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{t("cmw." + key)}</span>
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
