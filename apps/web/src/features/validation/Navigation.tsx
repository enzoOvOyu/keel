import "./i18n";
import {
  Activity,
  Building2,
  ChevronRight,
  CircuitBoard,
  ClipboardCheck,
  Network,
  ServerCog,
  Signature,
} from "lucide-react";
import { useTranslation } from "react-i18next";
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
  SidebarMenuAction,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@keel/ui/components/sidebar";
import {
  Link,
  useLocation,
  useSearchParams,
  useWorkspaceLocation,
} from "@/routing";
import { useEngineering } from "../project/context";
import { withDeliveryScope } from "./delivery-api";

const pages = [
  ["facilities", "sidebarFacilities", Building2],
  ["network", "sidebarNetwork", Network],
  ["baseline", "sidebarBaseline", ServerCog],
  ["gpu-communication", "sidebarGpuCommunication", CircuitBoard],
  ["stability", "sidebarStability", Activity],
  ["acceptance", "sidebarSignoff", Signature],
] as const;

export function ValidationNavigation() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { projectId } = useWorkspaceLocation();
  const [params] = useSearchParams();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const context = useEngineering();
  if (projectId && !context.data?.permissions.includes("validation.read"))
    return null;
  const active =
    pathname === "/validation" || pathname.startsWith("/validation/");
  const title = t("validation.title");
  const destination = (page: string) =>
    withDeliveryScope(
      "/validation/" + page,
      active ? params : new URLSearchParams(),
    );
  const selected = (page: string) =>
    pathname === "/validation/" + page ||
    pathname.startsWith("/validation/" + page + "/") ||
    (page === "facilities" && pathname.startsWith("/validation/lifecycle"));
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
              <ClipboardCheck />
              <span>{title}</span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="right" align="start">
            {pages.map(([page, label, Icon]) => (
              <DropdownMenuItem asChild key={page}>
                <Link
                  to={destination(page)}
                  onClick={close}
                  aria-current={selected(page) ? "page" : undefined}
                >
                  <Icon />
                  {t("validation." + label)}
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
      className="group/validation"
    >
      <SidebarMenuItem>
        <SidebarMenuButton asChild tooltip={title} isActive={active}>
          <Link to={destination("facilities")} onClick={close}>
            <ClipboardCheck />
            <span>{title}</span>
          </Link>
        </SidebarMenuButton>
        <CollapsibleTrigger asChild>
          <SidebarMenuAction
            aria-label={t("validation.toggleWorkspaces")}
            title={t("validation.toggleWorkspaces")}
          >
            <ChevronRight
              className="size-4 transition-transform group-data-[state=open]/validation:rotate-90 motion-reduce:transition-none"
              aria-hidden
            />
          </SidebarMenuAction>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {pages.map(([page, label, Icon]) => (
              <SidebarMenuSubItem key={page}>
                <SidebarMenuSubButton asChild isActive={selected(page)}>
                  <Link
                    to={destination(page)}
                    onClick={close}
                    aria-current={selected(page) ? "page" : undefined}
                  >
                    <Icon />
                    <span>{t("validation." + label)}</span>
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
