import "./i18n";
import { Link, useLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import {
  EthernetPort,
  ChevronRight,
  ServerCog,
  RadioTower,
  PanelsTopLeft,
  Network,
  ListChecks,
} from "lucide-react";
import {
  fabricDestination,
  fabricSection,
  type FabricSection,
} from "./navigation";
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
const pages = [
  ["devices", ServerCog],
  ["ztp", RadioTower],
  ["plan", PanelsTopLeft],
  ["architecture", Network],
  ["tasks", ListChecks],
] as const;
export function FabricNavigation() {
  const { t } = useTranslation();
  const { pathname, search } = useLocation();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const active = pathname === "/fabric" || pathname.startsWith("/fabric/");
  const params = new URLSearchParams(active ? search : "");
  const section = fabricSection(pathname, params);
  const selected = (key: FabricSection) =>
    active &&
    (key === "plan"
      ? section === "plan" || section === "configuration"
      : section === key);
  const close = () => setOpenMobile(false);
  if (state === "collapsed" && !isMobile)
    return (
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              tooltip={t("fabricUI.title")}
              isActive={active}
              aria-label={t("fabricUI.title")}
            >
              <EthernetPort />
              <span>{t("fabricUI.title")}</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start" className="min-w-48">
            <DropdownMenuLabel>{t("fabricUI.title")}</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {pages.map(([key, Icon]) => (
              <DropdownMenuItem key={key} asChild>
                <Link
                  to={fabricDestination(key, params)}
                  aria-current={selected(key) ? "page" : undefined}
                  onClick={() => {
                    close();
                  }}
                >
                  <Icon />
                  {t("fabricUI." + (key === "plan" ? "workbench" : key))}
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
      className="group/fabric"
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton
            isActive={active}
            tooltip={t("fabricUI.title")}
            aria-label={t("fabricUI.title")}
          >
            <EthernetPort />
            <span>{t("fabricUI.title")}</span>
            <ChevronRight className="ml-auto size-4 transition-transform group-data-[state=open]/fabric:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {pages.map(([key, Icon]) => (
              <SidebarMenuSubItem key={key}>
                <SidebarMenuSubButton asChild isActive={selected(key)}>
                  <Link
                    to={fabricDestination(key, params)}
                    onClick={() => {
                      close();
                    }}
                    aria-current={selected(key) ? "page" : undefined}
                  >
                    <Icon />
                    <span>
                      {t("fabricUI." + (key === "plan" ? "workbench" : key))}
                    </span>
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
