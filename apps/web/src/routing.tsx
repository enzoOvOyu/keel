// Project-aware navigation delegates routing and history to React Router.
import * as Router from "react-router-dom";
import { forwardRef, useCallback } from "react";
export * from "react-router-dom";
export const projectFromURL = () =>
  window.location.pathname.match(/^\/projects\/([^/]+)/)?.[1];
const engineering =
  /^\/(cmdb|kickoff|topology|fabric|provision|flows)(\/|\?|$)/;
function scoped(to: Router.To, id = projectFromURL()): Router.To {
  const path = typeof to === "string" ? to : to.pathname;
  if (!path || !engineering.test(path)) return to;
  if (!id) return "/projects";
  const target =
    typeof to === "string"
      ? `/projects/${id}${to}`
      : `/projects/${id}${path}${to.search || ""}${to.hash || ""}`;
  const url = new URL(target, window.location.origin);
  const deployment = new URLSearchParams(window.location.search).get(
    "deployment_id",
  );
  if (deployment && !url.searchParams.has("deployment_id"))
    url.searchParams.set("deployment_id", deployment);
  return url.pathname + url.search + url.hash;
}
export const Link = forwardRef<HTMLAnchorElement, Router.LinkProps>(
  (props, ref) => <Router.Link {...props} to={scoped(props.to)} ref={ref} />,
);
export const NavLink = forwardRef<HTMLAnchorElement, Router.NavLinkProps>(
  (props, ref) => <Router.NavLink {...props} to={scoped(props.to)} ref={ref} />,
);
export function Navigate(props: Router.NavigateProps) {
  return <Router.Navigate {...props} to={scoped(props.to)} />;
}
export function useNavigate(): Router.NavigateFunction {
  const navigate = Router.useNavigate();
  const project = projectFromURL();
  return useCallback(
    (to: Router.To | number, options?: Router.NavigateOptions) =>
      typeof to === "number"
        ? navigate(to)
        : navigate(scoped(to, project), options),
    [navigate, project],
  ) as Router.NavigateFunction;
}
export function useLocation() {
  const location = Router.useLocation();
  return {
    ...location,
    pathname: location.pathname.replace(
      /^\/projects\/[^/]+(?=\/(cmdb|kickoff|topology|fabric|provision|flows)(\/|$))/,
      "",
    ),
  };
}

export function useSearchParams(
  defaultInit?: Router.URLSearchParamsInit,
): ReturnType<typeof Router.useSearchParams> {
  const [params, set] = Router.useSearchParams(defaultInit);
  const update = useCallback<Router.SetURLSearchParams>(
    (next, options) =>
      set((previous) => {
        const result = Router.createSearchParams(
          typeof next === "function" ? next(previous) : next,
        );
        if (!result.has("deployment_id") && previous.has("deployment_id"))
          result.set("deployment_id", previous.get("deployment_id")!);
        return result;
      }, options),
    [set],
  );
  return [params, update];
}
