import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  timeout: 30_000,
  use: {
    baseURL: "http://127.0.0.1:4177",
    ...(process.env.SHELF_BROWSER
      ? { launchOptions: { executablePath: process.env.SHELF_BROWSER } }
      : {}),
  },
  webServer:
    process.env.SHELF_COMPOSE_SMOKE === "1"
      ? undefined
      : {
          command:
            "node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 4177 --strictPort",
          url: "http://127.0.0.1:4177",
          reuseExistingServer: !process.env.CI,
        },
});
