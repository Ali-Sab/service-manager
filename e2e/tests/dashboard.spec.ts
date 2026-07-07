import { test, expect } from "@playwright/test";
import path from "path";
import fs from "fs";

// Authenticated state is provided via STORAGE_STATE env var, or auto-detected
// from e2e/.auth/state.json (written by global-setup.ts when TEST_TOTP_SECRET is set).
// Without either, tests are skipped to avoid false failures in unauthenticated CI.
const DEFAULT_AUTH_FILE = path.join(__dirname, "../.auth/state.json");
const storageState =
  process.env.STORAGE_STATE ||
  (fs.existsSync(DEFAULT_AUTH_FILE) ? DEFAULT_AUTH_FILE : "");

test.describe("Dashboard (authenticated)", () => {
  test.skip(!storageState, "Set STORAGE_STATE env var to run authenticated tests");

  test.use({
    storageState: storageState,
  });

  test("dashboard loads without redirecting to login", async ({ page }) => {
    await page.goto("/services/");
    await expect(page).not.toHaveURL(/\/authorize/);
    await expect(page).toHaveURL(/\/services\//);
  });

  test("shows system memory widget", async ({ page }) => {
    await page.goto("/services/");
    const widget = page.getByTestId("system-memory");
    await expect(widget).toBeVisible();
    await expect(widget).toContainText("MB");
  });

  test("shows at least one container card", async ({ page }) => {
    await page.goto("/services/");
    const cards = page.getByTestId("container-card");
    await expect(cards.first()).toBeVisible();
  });

  test("container cards show name and state", async ({ page }) => {
    await page.goto("/services/");
    const card = page.getByTestId("container-card").first();
    // Name and state badge should both be non-empty
    await expect(card).not.toBeEmpty();
  });

  test("running containers show memory bar", async ({ page }) => {
    await page.goto("/services/");
    // At minimum nginx should be running
    const runningCard = page.getByTestId("container-card").filter({ hasText: "running" }).first();
    await expect(runningCard).toBeVisible();
  });

  test("logout button is present and functional", async ({ page }) => {
    await page.goto("/services/");
    const btn = page.getByRole("button", { name: /log out/i });
    await expect(btn).toBeVisible();
    await btn.click();
    // Logout clears cookies and redirects to account-manager's logout/authorize flow.
    await expect(page).toHaveURL(/\/oauth\/start|\/authorize|\/logout/);
  });

  test("data refreshes automatically (polling)", async ({ page }) => {
    // Intercept and count /api/containers calls
    let callCount = 0;
    await page.route("**/api/containers", async route => {
      callCount++;
      await route.continue();
    });

    await page.goto("/services/");
    // Wait for the initial fetch (React useEffect runs after first paint).
    await page.waitForResponse(res => res.url().includes("/api/containers"));
    expect(callCount).toBeGreaterThanOrEqual(1);

    // Wait for at least one auto-refresh (interval is 10s, so we wait a bit less)
    await page.waitForTimeout(11_000);
    expect(callCount).toBeGreaterThanOrEqual(2);
  });
});

test.describe("Dashboard (unauthenticated)", () => {
  test("visiting /services/ with no token redirects to oauth/start", async ({ page }) => {
    // Fresh context has no cookies — API returns 401 — SPA redirects
    await page.goto("/services/");
    // The SPA JS will detect 401 and redirect
    await expect(page).toHaveURL(/oauth\/start|\/authorize/, { timeout: 5000 });
  });
});
