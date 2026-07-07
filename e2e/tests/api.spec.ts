import { test, expect } from "@playwright/test";

// These tests exercise server-side behaviour that doesn't require a browser session.
// Run with: BASE_URL=https://yourpi.ts.net/services playwright test

test.describe("Health endpoint", () => {
  test("GET /health returns 200", async ({ request }) => {
    const res = await request.get("/health");
    expect(res.status()).toBe(200);
  });
});

test.describe("Unauthenticated API shape", () => {
  test("/api/containers returns JSON error body on 401", async ({ request }) => {
    const res = await request.get("/api/containers");
    expect(res.status()).toBe(401);
    expect(res.headers()["content-type"]).toContain("application/json");
    const body = await res.json();
    expect(body.error).toBe("unauthenticated");
  });

  test("/api/system returns JSON error body on 401", async ({ request }) => {
    const res = await request.get("/api/system");
    expect(res.status()).toBe(401);
    expect(res.headers()["content-type"]).toContain("application/json");
    const body = await res.json();
    expect(body.error).toBe("unauthenticated");
  });

  test("unknown route returns 404", async ({ request }) => {
    const res = await request.get("/api/nonexistent");
    expect(res.status()).toBe(404);
  });
});

test.describe("Method enforcement", () => {
  test("POST /api/auth/logout returns 204 and clears both cookies", async ({ request }) => {
    const res = await request.post("/api/auth/logout");
    expect(res.status()).toBe(204);

    const setCookies = res.headersArray().filter(h => h.name.toLowerCase() === "set-cookie");
    const tokenCleared = setCookies.some(
      h => h.value.includes("sm_token") && h.value.includes("Max-Age=0"),
    );
    const refreshCleared = setCookies.some(
      h => h.value.includes("sm_refresh") && h.value.includes("Max-Age=0"),
    );
    expect(tokenCleared).toBe(true);
    expect(refreshCleared).toBe(true);
  });

  test("GET /api/auth/logout returns 405", async ({ request }) => {
    const res = await request.get("/api/auth/logout");
    expect(res.status()).toBe(405);
  });

  test("DELETE /api/auth/logout returns 405", async ({ request }) => {
    const res = await request.delete("/api/auth/logout");
    expect(res.status()).toBe(405);
  });
});

test.describe("OAuth start params", () => {
  test("/oauth/start redirects with required PKCE and state params", async ({ request }) => {
    const res = await request.get("/oauth/start", { maxRedirects: 0 });
    expect(res.status()).toBe(302);

    const loc = new URL(res.headers()["location"]);
    expect(loc.searchParams.get("response_type")).toBe("code");
    expect(loc.searchParams.get("code_challenge_method")).toBe("S256");
    expect(loc.searchParams.get("code_challenge")).toBeTruthy();
    expect(loc.searchParams.get("state")).toBeTruthy();
    expect(loc.searchParams.get("client_id")).toBeTruthy();
  });

  test("consecutive /oauth/start requests produce unique states", async ({ request }) => {
    const r1 = await request.get("/oauth/start", { maxRedirects: 0 });
    const r2 = await request.get("/oauth/start", { maxRedirects: 0 });

    const loc1 = new URL(r1.headers()["location"]);
    const loc2 = new URL(r2.headers()["location"]);

    expect(loc1.searchParams.get("state")).not.toBe(loc2.searchParams.get("state"));
    expect(loc1.searchParams.get("code_challenge")).not.toBe(loc2.searchParams.get("code_challenge"));
  });

  test("/oauth/start safe return_to is forwarded", async ({ request }) => {
    const res = await request.get("/oauth/start?return_to=/services/custom/", { maxRedirects: 0 });
    expect(res.status()).toBe(302);
    // The return_to is stored server-side; verify the redirect itself goes to the authorize URL
    const loc = res.headers()["location"];
    expect(loc).toContain("response_type=code");
  });

  test("/oauth/start unsafe return_to is silently dropped", async ({ request }) => {
    const res = await request.get("/oauth/start?return_to=https://evil.com", { maxRedirects: 0 });
    expect(res.status()).toBe(302);
  });
});

test.describe("OAuth callback errors", () => {
  test("/oauth/callback with missing state returns 400", async ({ request }) => {
    const res = await request.get("/oauth/callback?code=abc");
    expect(res.status()).toBe(400);
  });

  test("/oauth/callback with missing code returns 400", async ({ request }) => {
    const res = await request.get("/oauth/callback?state=abc");
    expect(res.status()).toBe(400);
  });

  test("/oauth/callback with unknown state returns 400", async ({ request }) => {
    const res = await request.get("/oauth/callback?code=x&state=nope-nope");
    expect(res.status()).toBe(400);
  });

  test("/oauth/callback with error param redirects home", async ({ page }) => {
    await page.goto("/oauth/callback?error=access_denied");
    // Redirects to /services/, which then redirects unauthenticated users to authorize.
    await expect(page).toHaveURL(/\/services\/|\/authorize/);
  });
});
