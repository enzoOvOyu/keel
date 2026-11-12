import "./i18n";
import { Link, useLocation } from "@/routing";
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
export const topologyPages = [
  ["global", "/topology/global", LayoutDashboard],
  ["fabric", "/topology/fabric", GitBranch],
  ["cabling", "/topology/cabling", List],
  ["trace", "/topology/trace", Library],
  ["racks", "/topology/racks", Box],
] as const;
export function TopologyNavigation() {
  const { t } = useTranslation();
  const { pathname, search } = useLocation();
  const pinned = new URLSearchParams();
  const current = new URLSearchParams(search);
  for (const key of [
    "revision",
    "cmdb_revision",
    "network",
    "root",
    "deployment_id",
    "stage",
    "release",
    "release_id",
    "q",
    "selected",
    "selected_kind",
    "rack",
    "port",
    "cable",
    "face",
    "focus",
    "filter",
    "snapshot",
    "return_to",
    "global_layer",
    "global_pod",
    "global_detail",
    "global_group_cursor",
    "global_uplink_cursor",
    "network_layer",
    "network_x",
    "network_y",
    "network_zoom",
  ])
    if (current.has(key)) pinned.set(key, current.get(key)!);
  const destination = (path: string) =>
    path + (pinned.size ? "?" + pinned.toString() : "");
  const selectedView =
    new URLSearchParams(search).get("view") ||
    pathname.split("/")[2] ||
    "global";
  const { state, isMobile, setOpenMobile } = useSidebar();
  const active = pathname === "/topology" || pathname.startsWith("/topology/");
  const selected = (path: string) =>
    active && selectedView === path.split("/")[2];
  const close = () => setOpenMobile(false);
  if (state === "collapsed" && !isMobile)
    return (
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              tooltip={t("topo.preview")}
              isActive={active}
              aria-label="Topology"
            >
              <Box />
              <span>Topology</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start" className="min-w-48">
            <DropdownMenuLabel>Topology</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {topologyPages.map(([key, path, Icon]) => (
              <DropdownMenuItem key={path} asChild>
                <Link
                  to={destination(path)}
                  aria-current={selected(path) ? "page" : undefined}
                  onClick={close}
                >
                  <Icon />
                  {t("topo." + key)}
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
      className="group/topology"
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton
            isActive={active}
            tooltip={t("topo.preview")}
            aria-label="Topology"
          >
            <Box />
            <span>Topology</span>
            <ChevronRight className="ml-auto size-4 transition-transform group-data-[state=open]/topology:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {topologyPages.map(([key, path, Icon]) => (
              <SidebarMenuSubItem key={path}>
                <SidebarMenuSubButton asChild isActive={selected(path)}>
                  <Link
                    to={destination(path)}
                    onClick={close}
                    aria-current={selected(path) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{t("topo." + key)}</span>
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
