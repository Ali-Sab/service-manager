import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { api } from "../api";

// Give jsdom a writable location so we can observe href assignments.
const location = { href: "http://localhost/services/", pathname: "/services/" };
Object.defineProperty(window, "location", { value: location, writable: true });

beforeEach(() => {
  location.href = "http://localhost/services/";
  vi.stubGlobal("fetch", vi.fn());
});

afterEach(() => {
  vi.restoreAllMocks();
});

function mockFetch(status: number, body: unknown) {
  vi.mocked(fetch).mockResolvedValueOnce({
    status,
    ok: status >= 200 && status < 300,
    json: () => Promise.resolve(body),
  } as Response);
}

describe("api.containers", () => {
  it("returns parsed JSON on 200", async () => {
    const payload = [{ id: "abc", name: "nginx" }];
    mockFetch(200, payload);
    const result = await api.containers();
    expect(result).toEqual(payload);
  });

  it("throws on 500", async () => {
    mockFetch(500, {});
    await expect(api.containers()).rejects.toThrow("500");
  });

  it("redirects to oauth/start on 401 and never resolves", async () => {
    mockFetch(401, {});
    let settled = false;
    api.containers().finally(() => { settled = true; });
    // yield to microtask queue so the fetch/then chain runs
    await new Promise(r => setTimeout(r, 0));
    expect(location.href).toContain("/oauth/start");
    expect(location.href).toContain("return_to=");
    expect(settled).toBe(false);
  });
});

describe("api.system", () => {
  it("returns parsed JSON on 200", async () => {
    const payload = { memTotalKB: 2000, memUsedKB: 1000, memFreeKB: 1000, memUsedPct: 50 };
    mockFetch(200, payload);
    const result = await api.system();
    expect(result).toEqual(payload);
  });

  it("throws on non-200, non-401 status", async () => {
    mockFetch(503, {});
    await expect(api.system()).rejects.toThrow("503");
  });
});

describe("api.logout", () => {
  it("issues a POST to /services/api/auth/logout", async () => {
    vi.mocked(fetch).mockResolvedValueOnce({ status: 204, ok: true, headers: new Headers() } as Response);
    await api.logout();
    expect(fetch).toHaveBeenCalledWith("/services/api/auth/logout", { method: "POST" });
  });

  it("navigates to X-Logout-URL when the response carries one", async () => {
    const logoutURL = "https://example.test/logged-out";
    vi.mocked(fetch).mockResolvedValueOnce({
      status: 204,
      ok: true,
      headers: new Headers({ "X-Logout-URL": logoutURL }),
    } as Response);
    await api.logout();
    expect(location.href).toBe(logoutURL);
  });
});
