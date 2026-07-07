import { defineConfig, devices } from "@playwright/test";

// BASE_URL should point to the nginx entry for service-manager when running
// against a real stack, or the test container (port 8099) for the shared test env.
const BASE_URL = process.env.BASE_URL ?? "http://localhost:8099";

// Wire in global setup when TEST_TOTP_SECRET is available (shared test env).
const globalSetup = process.env.TEST_TOTP_SECRET
  ? require.resolve("./global-setup")
  : undefined;

export default defineConfig({
  testDir: "./tests",
  timeout: 30_000,
  retries: process.env.CI ? 2 : 0,
  reporter: process.env.CI ? "github" : "list",
  globalSetup,
  use: {
    baseURL: BASE_URL,
    // Cookies are httpOnly so we can't inspect them directly; use storageState for auth.
    ignoreHTTPSErrors: true, // Tailscale cert is self-signed in homelab; TLS config is validated separately
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
});
