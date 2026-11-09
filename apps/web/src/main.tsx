import React from "react";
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
const queryClient = new QueryClient();
ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <SessionProvider>
          <App />
        </SessionProvider>
        <Toaster position="bottom-right" closeButton />
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
);
