import { defineConfig } from '@playwright/test';
export default defineConfig({testDir:'./tests',use:{baseURL:process.env.UI_BASE_URL||'http://127.0.0.1:5174',headless:true},reporter:'list'});
