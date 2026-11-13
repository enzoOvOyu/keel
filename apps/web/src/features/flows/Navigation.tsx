import "./i18n";
import { Link, useLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import { Box, ChevronRight, List, Library, GitBranch } from "lucide-react";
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
export const flowsPages = [
  ["workbench", "/flows/workbench/main/flows", GitBranch],
  ["jobs", "/flows/jobs", Library],
  ["executions", "/flows/executions", List],
] as const;
export function FlowsNavigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const active = pathname === "/flows" || pathname.startsWith("/flows/");
  const selected = (path: string) =>
    path.includes("/workbench/")
      ? pathname.startsWith("/flows/workbench/")
      : pathname === path || pathname.startsWith(path + "/");
  const close = () => setOpenMobile(false);
  if (state === "collapsed" && !isMobile)
    return (
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              tooltip={t("flows.title")}
              isActive={active}
              aria-label="Flows"
            >
              <Box />
              <span>Flows</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start" className="min-w-48">
            <DropdownMenuLabel>Flows</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {flowsPages.map(([key, path, Icon]) => (
              <DropdownMenuItem key={path} asChild>
                <Link
                  to={path}
                  aria-current={selected(path) ? "page" : undefined}
                  onClick={(event) => {
                    close();
                    if (path.includes("/workbench/")) {
                      event.preventDefault();
                      const project =
                        window.location.pathname.match(
                          /^\/projects\/([^/]+)/,
                        )?.[1];
                      window.location.assign(
                        project ? `/projects/${project}${path}` : "/projects",
                      );
                    }
                  }}
                >
                  <Icon />
                  {t("flows." + key)}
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
      className="group/flows"
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton
            isActive={active}
            tooltip={t("flows.title")}
            aria-label="Flows"
          >
            <Box />
            <span>Flows</span>
            <ChevronRight className="ml-auto size-4 transition-transform group-data-[state=open]/flows:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {flowsPages.map(([key, path, Icon]) => (
              <SidebarMenuSubItem key={path}>
                <SidebarMenuSubButton asChild isActive={selected(path)}>
                  <Link
                    to={path}
                    onClick={(event) => {
                      close();
                      if (path.includes("/workbench/")) {
                        event.preventDefault();
                        const project =
                          window.location.pathname.match(
                            /^\/projects\/([^/]+)/,
                          )?.[1];
                        window.location.assign(
                          project ? `/projects/${project}${path}` : "/projects",
                        );
                      }
                    }}
                    aria-current={selected(path) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{t("flows." + key)}</span>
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
