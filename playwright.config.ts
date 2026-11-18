import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./tests",
  workers: 1,
  use: {
    baseURL: process.env.UI_BASE_URL || "http://localhost:8999",
    headless: true,
    actionTimeout: 10000,
  },
  reporter: "list",
});
