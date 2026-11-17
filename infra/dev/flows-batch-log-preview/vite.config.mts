import { mergeConfig } from "vite";
import { fileURLToPath } from "node:url";
import base from "../../../apps/web/vite.config.ts";
const root = fileURLToPath(new URL("../../..", import.meta.url));
export default mergeConfig(base, {
  preview: { proxy: base.server?.proxy, allowedHosts: true },
  cacheDir: "/tmp/keel-flows-batch-log-vite-cache",
  server: {
    fs: {
      allow: [
        "/tmp/keel-flows-batch-log-vite-cache",
        root,
        "/home/ubuntu/work/keel/node_modules",
        "/home/ubuntu/work/keel/apps/web/node_modules",
      ],
    },
  },
});
