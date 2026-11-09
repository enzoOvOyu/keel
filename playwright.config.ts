import { defineConfig } from '@playwright/test';
export default defineConfig({testDir:'./tests',globalSetup:'./tests/setup.ts',use:{baseURL:process.env.UI_BASE_URL||'http://localhost:5174',headless:true},reporter:'list'});
