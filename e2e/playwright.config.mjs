import { defineConfig } from '@playwright/test';
export default defineConfig({
  testDir: '.',
  testMatch: '*.spec.mjs',
  webServer: { command: `node serve.mjs ${process.env.PUBLIC_DIR ?? '../public'} 8123`, url: 'http://127.0.0.1:8123/lab/', reuseExistingServer: false },
  use: { baseURL: 'http://127.0.0.1:8123' },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1280, height: 800 } } },
    { name: 'phone', use: { viewport: { width: 375, height: 740 }, hasTouch: true } },
  ],
});
