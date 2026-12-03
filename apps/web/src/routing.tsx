// Project-aware navigation delegates routing and history to React Router.
import * as Router from "react-router-dom";
import { createContext, forwardRef, useCallback, useContext } from "react";
export * from "react-router-dom";
export const projectFromURL = () =>
  window.location.pathname.match(/^\/projects\/([^/]+)/)?.[1];
const engineering =
  /^\/(cmdb|kickoff|topology|fabric|provision|flows|validation)(\/|\?|$)/;
export const ProjectSelection = createContext<
  ((destination: string) => void) | null
>(null);

export function useWorkspaceLocation() {
  const { pathname, search } = Router.useLocation();
  const params = new URLSearchParams(search);
  const projectId = pathname.match(/^\/projects\/([^/]+)/)?.[1];
  if (projectId) {
    return {
      projectId,
      deploymentId: params.get("deployment_id") || undefined,
    };
  }
  const fleet = pathname === "/fleet" || pathname.startsWith("/fleet/");
  if (!fleet) return {};
  const workspaceProject = params.get("workspace_project_id");
  if (workspaceProject) {
    return {
      projectId: workspaceProject,
      deploymentId: params.get("workspace_deployment_id") || undefined,
    };
  }
  const fleetScope = params.get("scope");
  return {
    projectId:
      fleetScope === "project" || fleetScope === "deployment"
        ? params.get("project_id") || undefined
        : undefined,
    deploymentId:
      fleetScope === "deployment"
        ? params.get("deployment_id") || undefined
        : undefined,
  };
}

export function projectOverviewPath(projectId?: string, deploymentId?: string) {
  if (!projectId) return "/";
  const query = deploymentId
    ? "?" + new URLSearchParams({ deployment_id: deploymentId })
    : "";
  return `/projects/${projectId}/overview${query}`;
}

export function projectModulePath(
  projectId: string,
  destination: string,
  deploymentId?: string,
) {
  const url = new URL(
    `/projects/${projectId}${destination}`,
    window.location.origin,
  );
  if (deploymentId && !url.searchParams.has("deployment_id"))
    url.searchParams.set("deployment_id", deploymentId);
  return url.pathname + url.search + url.hash;
}

function scoped(
  to: Router.To,
  { projectId: id, deploymentId }: ReturnType<typeof useWorkspaceLocation>,
): Router.To {
  const path = typeof to === "string" ? to : to.pathname;
  if (!path || !engineering.test(path)) return to;
  if (!id) return "/projects";
  const destination =
    typeof to === "string" ? to : `${path}${to.search || ""}${to.hash || ""}`;
  return projectModulePath(id, destination, deploymentId);
}
export const Link = forwardRef<HTMLAnchorElement, Router.LinkProps>(
  (props, ref) => {
    const scope = useWorkspaceLocation();
    const selectProject = useContext(ProjectSelection);
    const destination = props.to;
    return (
      <Router.Link
        {...props}
        to={scoped(destination, scope)}
        ref={ref}
        onClick={(event) => {
          props.onClick?.(event);
          if (
            !event.defaultPrevented &&
            !scope.projectId &&
            selectProject &&
            typeof destination === "string" &&
            engineering.test(destination)
          ) {
            event.preventDefault();
            selectProject(destination);
          }
        }}
      />
    );
  },
);
export const NavLink = forwardRef<HTMLAnchorElement, Router.NavLinkProps>(
  (props, ref) => {
    const scope = useWorkspaceLocation();
    return <Router.NavLink {...props} to={scoped(props.to, scope)} ref={ref} />;
  },
);
export function Navigate(props: Router.NavigateProps) {
  return (
    <Router.Navigate {...props} to={scoped(props.to, useWorkspaceLocation())} />
  );
}
export function useNavigate(): Router.NavigateFunction {
  const navigate = Router.useNavigate();
  const { projectId, deploymentId } = useWorkspaceLocation();
  return useCallback(
    (to: Router.To | number, options?: Router.NavigateOptions) =>
      typeof to === "number"
        ? navigate(to)
        : navigate(scoped(to, { projectId, deploymentId }), options),
    [navigate, projectId, deploymentId],
  ) as Router.NavigateFunction;
}
export function useLocation() {
  const location = Router.useLocation();
  return {
    ...location,
    pathname: location.pathname.replace(
      /^\/projects\/[^/]+(?=\/(cmdb|kickoff|topology|fabric|provision|flows|validation)(\/|$))/,
      "",
    ),
  };
}

export function useSearchParams(
  defaultInit?: Router.URLSearchParamsInit,
): ReturnType<typeof Router.useSearchParams> {
  const [params, set] = Router.useSearchParams(defaultInit);
  const { pathname } = Router.useLocation();
  const projectRoute = /^\/projects\/[^/]+(?:\/|$)/.test(pathname);
  const update = useCallback<Router.SetURLSearchParams>(
    (next, options) =>
      set((previous) => {
        const result = Router.createSearchParams(
          typeof next === "function" ? next(previous) : next,
        );
        if (
          projectRoute &&
          !result.has("deployment_id") &&
          previous.has("deployment_id")
        )
          result.set("deployment_id", previous.get("deployment_id")!);
        return result;
      }, options),
    [set, projectRoute],
  );
  return [params, update];
}
