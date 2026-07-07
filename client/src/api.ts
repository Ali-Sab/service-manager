import type { ContainerInfo, SystemInfo } from "./types";

async function apiFetch<T>(path: string): Promise<T> {
  const res = await fetch(path);
  if (res.status === 401) {
    window.location.href = "/services/oauth/start?return_to=" + encodeURIComponent(window.location.pathname);
    return new Promise(() => {}); // suspend — redirect is in flight
  }
  if (!res.ok) throw new Error(`${path}: ${res.status}`);
  return res.json();
}

export const api = {
  containers: () => apiFetch<ContainerInfo[]>("/services/api/containers"),
  system: () => apiFetch<SystemInfo>("/services/api/system"),
  logout: async () => {
    const res = await fetch("/services/api/auth/logout", { method: "POST" });
    const logoutURL = res.headers.get("X-Logout-URL");
    if (logoutURL) window.location.href = logoutURL;
  },
};
