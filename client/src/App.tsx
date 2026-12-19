import { useEffect, useRef, useState, useCallback } from "react";
import { api } from "./api";
import { ContainerCard } from "./components/ContainerCard";
import { SystemMemory } from "./components/SystemMemory";
import { Tooltip } from "./components/Tooltip";
import { FAMILY_THEMES, schemeTheme, lastSchemeFor, useTheme, type ThemeFamily } from "./themes";
import type { ContainerInfo, SystemInfo } from "./types";

type Status = "loading" | "ok" | "error";
type SortBy = "name" | "cpu" | "memory";

function useRelativeTime(date: Date | null): string {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!date) return;
    const id = setInterval(() => setTick(t => t + 1), 1000);
    return () => clearInterval(id);
  }, [date]);
  if (!date) return "";
  const secs = Math.floor((Date.now() - date.getTime()) / 1000);
  if (secs < 5) return "just now";
  if (secs < 60) return `${secs}s ago`;
  return `${Math.floor(secs / 60)}m ago`;
}

function sortContainers(list: ContainerInfo[], by: SortBy): ContainerInfo[] {
  return [...list].sort((a, b) => {
    if (by === "cpu") return b.cpuPercent - a.cpuPercent;
    if (by === "memory") return b.memoryUsageBytes - a.memoryUsageBytes;
    return a.name.localeCompare(b.name);
  });
}

export function App() {
  const [containers, setContainers] = useState<ContainerInfo[]>([]);
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [status, setStatus] = useState<Status>("loading");
  const [error, setError] = useState("");
  const [lastRefreshed, setLastRefreshed] = useState<Date | null>(null);
  const [sortBy, setSortBy] = useState<SortBy>("name");
  const [stoppedOpen, setStoppedOpen] = useState(false);
  const [themeOpen, setThemeOpen] = useState(false);
  const pickerRef = useRef<HTMLDivElement>(null);
  const { theme, setTheme } = useTheme();
  const refreshLabel = useRelativeTime(lastRefreshed);
  const activeFamily = schemeTheme(theme);

  useEffect(() => {
    if (!themeOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setThemeOpen(false);
    };
    const onPointerDown = (e: PointerEvent) => {
      if (pickerRef.current && !pickerRef.current.contains(e.target as Node)) {
        setThemeOpen(false);
      }
    };
    document.addEventListener("keydown", onKeyDown);
    document.addEventListener("pointerdown", onPointerDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("pointerdown", onPointerDown);
    };
  }, [themeOpen]);

  const refresh = useCallback(async () => {
    try {
      const [c, s] = await Promise.all([api.containers(), api.system()]);
      setContainers(c);
      setSystem(s);
      setStatus("ok");
      setLastRefreshed(new Date());
    } catch (e) {
      setError(e instanceof Error ? e.message : "Unknown error");
      setStatus("error");
    }
  }, []);

  useEffect(() => {
    refresh();
    const id = setInterval(refresh, 10_000);
    return () => clearInterval(id);
  }, [refresh]);

  const handleLogout = () => { api.logout(); };

  const running = sortContainers(containers.filter(c => c.state === "running"), sortBy);
  const stopped = containers.filter(c => c.state !== "running");

  return (
    <div className="app">
      <header className="app-header">
        <div className="app-header-left">
          <h1 className="app-title">Service Manager</h1>
          {refreshLabel && (
            <Tooltip text={lastRefreshed?.toLocaleString() ?? ""}>
              <span className="app-updated" data-testid="refresh-label">Updated {refreshLabel}</span>
            </Tooltip>
          )}
        </div>
        <div className="app-header-right">
          <div className="theme-picker" ref={pickerRef}>
            <button
              type="button"
              className="btn btn-primary"
              aria-expanded={themeOpen}
              aria-controls="theme-panel"
              onClick={() => setThemeOpen(o => !o)}
            >
              Theme
            </button>
            {themeOpen && (
              <div className="theme-panel" id="theme-panel" aria-label="Theme">
                <div className="theme-gallery">
                  {(Object.keys(FAMILY_THEMES) as ThemeFamily[]).map((family) => {
                    const active = activeFamily === family;
                    const preview = active ? theme : lastSchemeFor(family, theme);
                    const previewScheme = preview.slice(family.length + 1);
                    return (
                      <button
                        key={family}
                        type="button"
                        className={`theme-card${active ? " active" : ""}`}
                        aria-pressed={active}
                        onClick={() => setTheme(preview)}
                      >
                        <span className="theme-card-preview" data-theme={family} data-scheme={previewScheme} aria-hidden="true">
                          <span className="tp-bar tp-title" />
                          <span className="tp-row"><i /><i /><i /></span>
                          <span className="tp-bar tp-btn" />
                        </span>
                        <span className="theme-card-label">{FAMILY_THEMES[family].label}</span>
                      </button>
                    );
                  })}
                </div>
                <div className="scheme-gallery">
                  {Object.entries(FAMILY_THEMES[activeFamily].schemes).map(([scheme, { label }]) => {
                    const id = `${activeFamily}-${scheme}`;
                    const active = theme === id;
                    return (
                      <button
                        key={scheme}
                        type="button"
                        className={`scheme-swatch${active ? " active" : ""}`}
                        aria-pressed={active}
                        onClick={() => setTheme(id)}
                      >
                        <span className="swatch-dots" data-theme={activeFamily} data-scheme={scheme} aria-hidden="true">
                          <i /><i /><i /><i />
                        </span>
                        <span className="scheme-swatch-name">{label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
          <a href="/accounts/" className="btn">My Account</a>
          <button className="btn" onClick={handleLogout}>Log out</button>
        </div>
      </header>

      {status === "loading" && <p className="msg">Loading…</p>}
      {status === "error"   && <p className="err">{error}</p>}

      {status === "ok" && (
        <main className="main">
          {system && <SystemMemory info={system} />}

          <section>
            <div className="section-header">
              <h2 className="section-title">Running ({running.length})</h2>
              <select
                className="sort-select"
                value={sortBy}
                onChange={e => setSortBy(e.target.value as SortBy)}
                aria-label="Sort containers by"
              >
                <option value="name">Sort: Name</option>
                <option value="cpu">Sort: CPU</option>
                <option value="memory">Sort: Memory</option>
              </select>
            </div>
            {running.length > 0 ? (
              <div className="grid">
                {running.map(c => <ContainerCard key={c.id} container={c} />)}
              </div>
            ) : (
              <p className="empty">No running containers.</p>
            )}
          </section>

          {stopped.length > 0 && (
            <section>
              <button className="stopped-toggle" onClick={() => setStoppedOpen(o => !o)}>
                <span aria-hidden="true">{stoppedOpen ? "▾" : "▸"}</span>
                <h2 className="section-title">Stopped ({stopped.length})</h2>
              </button>
              {stoppedOpen && (
                <div className="grid grid-stopped">
                  {stopped.map(c => <ContainerCard key={c.id} container={c} />)}
                </div>
              )}
            </section>
          )}
        </main>
      )}
    </div>
  );
}
