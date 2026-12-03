import "./i18n";
import {
  Link,
  useLocation,
  projectFromURL,
  useWorkspaceLocation,
} from "@/routing";
import { safeTopologyReturnTo } from "./state-model";
import { useTranslation } from "react-i18next";
import {
  Waypoints,
  Server,
  ChevronRight,
  Map,
  Cable,
  Route,
  Network,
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
  ["global", "/topology/global", Map],
  ["fabric", "/topology/fabric", Network],
  ["cabling", "/topology/cabling", Cable],
  ["trace", "/topology/trace", Route],
  ["racks", "/topology/racks", Server],
] as const;
export function TopologyNavigation() {
  const { t } = useTranslation();
  const { pathname, search } = useLocation();
  const { projectId } = useWorkspaceLocation();
  const pinned = new URLSearchParams();
  const current = new URLSearchParams(projectId ? search : "");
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
    "row",
    "col",
    "bundle",
    "member",
    "member_root",
    "scope",
    "group",
    "network_overview",
    "global_cluster",
    "global_focus",
    "global_mode",
    "rackmap_x",
    "rackmap_y",
    "rackmap_zoom",
    "global_directory",
    "global_x",
    "global_y",
    "global_zoom",
    "global_layer",
    "global_pod",
    "global_detail",
    "global_group_cursor",
    "global_uplink_cursor",
    "network_layer",
    "network_asset",
    "network_tier",
    "network_mode",
    "overview_cursor",
    "overview_bundle_cursor",
    "overview_bundle_group",
    "hardware_components_cursor",
    "hardware_relationships_cursor",
    "network_flow_x",
    "network_flow_y",
    "network_flow_zoom",
    "network_x",
    "network_y",
    "network_zoom",
  ])
    if (current.has(key)) pinned.set(key, current.get(key)!);
  const destination = (path: string) => {
    const originGlobal =
      pathname === "/topology/global" ||
      ((pathname === "/topology" || pathname === "/topology/") &&
        (current.get("view") ?? "global") === "global");
    const target = new URLSearchParams(pinned);
    if (path === "/topology/fabric" && originGlobal) {
      target.set("return_to", window.location.pathname + search);
      const root =
        current.get("global_focus") ||
        current.get("rack") ||
        current.get("root");
      if (root) {
        target.set("root", root);
        if (current.has("member"))
          target.set(
            "member_root",
            current.get("member_root") ?? current.get("root") ?? "",
          );
      }
    }
    if (path === "/topology/global" && !originGlobal) {
      const saved = safeTopologyReturnTo(
        current.get("return_to"),
        projectFromURL() ?? "",
      );
      if (saved) {
        const url = new URL(saved, window.location.origin);
        if (
          url.pathname.endsWith("/topology/global") ||
          (url.pathname.endsWith("/topology") &&
            (url.searchParams.get("view") ?? "global") === "global")
        )
          return saved;
      }
    }
    return path + (target.size ? "?" + target.toString() : "");
  };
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
              <Waypoints />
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
            <Waypoints />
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
