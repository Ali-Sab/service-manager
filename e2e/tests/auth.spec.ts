import { test, expect } from "@playwright/test";

// These tests assume the stack is up (Go backend + account-manager).
// Run with: BASE_URL=https://yourpi.ts.net/services playwright test

test.describe("Authentication", () => {
  test("unauthenticated request to /api/containers returns 401", async ({ request }) => {
    const res = await request.get("/api/containers");
    expect(res.status()).toBe(401);
    const body = await res.json();
    expect(body.error).toBe("unauthenticated");
  });

  test("unauthenticated request to /api/system returns 401", async ({ request }) => {
    const res = await request.get("/api/system");
    expect(res.status()).toBe(401);
  });

  test("/oauth/start redirects to account-manager authorize endpoint", async ({ page }) => {
    const res = await page.goto("/oauth/start");
    // Should end up on account-manager's authorize/login page
    await expect(page).toHaveURL(/\/authorize/);
  });

  test("/oauth/start includes PKCE and state params", async ({ page }) => {
    let authorizeURL = "";
    page.on("request", req => {
      if (req.url().includes("/authorize")) authorizeURL = req.url();
    });
    await page.goto("/oauth/start");

    const u = new URL(authorizeURL);
    expect(u.searchParams.get("response_type")).toBe("code");
    expect(u.searchParams.get("code_challenge_method")).toBe("S256");
    expect(u.searchParams.get("code_challenge")).toBeTruthy();
    expect(u.searchParams.get("state")).toBeTruthy();
    expect(u.searchParams.get("client_id")).toBeTruthy();
  });

  test("two /oauth/start requests use different states", async ({ request }) => {
    const r1 = await request.get("/oauth/start", { maxRedirects: 0 });
    const r2 = await request.get("/oauth/start", { maxRedirects: 0 });

    const loc1 = new URL(r1.headers()["location"]);
    const loc2 = new URL(r2.headers()["location"]);

    expect(loc1.searchParams.get("state")).not.toBe(loc2.searchParams.get("state"));
    expect(loc1.searchParams.get("code_challenge")).not.toBe(loc2.searchParams.get("code_challenge"));
  });

  test("/oauth/callback with unknown state returns 400", async ({ request }) => {
    const res = await request.get("/oauth/callback?code=x&state=unknown-state");
    expect(res.status()).toBe(400);
  });

  test("/oauth/callback with access_denied redirects home", async ({ page }) => {
    const res = await page.goto("/oauth/callback?error=access_denied");
    // Redirects to /services/, which then redirects unauthenticated users to authorize.
    await expect(page).toHaveURL(/\/services\/|\/authorize/);
  });

  test("logout clears cookies", async ({ request }) => {
    const res = await request.post("/api/auth/logout");
    expect(res.status()).toBe(204);
    const setCookies = res.headersArray().filter(h => h.name.toLowerCase() === "set-cookie");
    // Go's http.Cookie{MaxAge: -1} serializes to Max-Age=0 on the wire.
    const tokenCleared = setCookies.some(h => h.value.includes("sm_token") && h.value.includes("Max-Age=0"));
    expect(tokenCleared).toBe(true);
  });
});
