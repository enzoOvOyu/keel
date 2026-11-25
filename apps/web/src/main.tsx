import React, { useMemo } from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import "./i18n";
import "./features/admin/i18n";
import "./features/project/i18n";
import "./features/cmdb/i18n";
import { SessionProvider } from "./features/auth/session";
import { Toaster } from "@keel/ui/components/sonner";
import "@keel/ui/styles.css";
import { App } from "./App";
import { useWorkspaceLocation } from "./routing";
function ProjectSession() {
  const { projectId, deploymentId } = useWorkspaceLocation();
  const project = projectId || "public";
  const queryClient = useMemo(() => new QueryClient(), [project]);
  return (
    <QueryClientProvider client={queryClient}>
      <SessionProvider
        key={project}
        projectId={projectId}
        deploymentId={deploymentId}
      >
        <App />
      </SessionProvider>
      <Toaster position="bottom-right" closeButton />
    </QueryClientProvider>
  );
}
ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <BrowserRouter>
      <ProjectSession />
    </BrowserRouter>
  </React.StrictMode>,
);
