import { defineConfig, devices } from "@playwright/test";

const onCI = Boolean(process.env.CI);

export default defineConfig({
  testDir: "./e2e",
  outputDir: "./e2e-results",
  forbidOnly: onCI,
  fullyParallel: true,
  reporter: onCI ? [["github"], ["list"]] : "list",
  use: { trace: "retain-on-failure" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
