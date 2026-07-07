import { useEffect, useState, useCallback } from "react";
import { api } from "./api";
import { ContainerCard } from "./components/ContainerCard";
import { SystemMemory } from "./components/SystemMemory";
import { Tooltip } from "./components/Tooltip";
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
  const refreshLabel = useRelativeTime(lastRefreshed);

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
    <div style={styles.root}>
      <header style={styles.header}>
        <div style={styles.headerLeft}>
          <h1 style={styles.h1}>Service Manager</h1>
          {refreshLabel && (
            <Tooltip text={lastRefreshed?.toLocaleString() ?? ""}>
              <span style={styles.refreshLabel} data-testid="refresh-label">Updated {refreshLabel}</span>
            </Tooltip>
          )}
        </div>
        <div style={styles.headerRight}>
          <a href="/accounts/" style={styles.accountLink}>My Account</a>
          <button style={styles.logoutBtn} onClick={handleLogout}>Log out</button>
        </div>
      </header>

      {status === "loading" && <p style={styles.msg}>Loading…</p>}
      {status === "error"   && <p style={styles.err}>{error}</p>}

      {status === "ok" && (
        <main style={styles.main}>
          {system && <SystemMemory info={system} />}

          <section>
            <div style={styles.sectionHeader}>
              <h2 style={styles.h2}>Running ({running.length})</h2>
              <select
                style={styles.sortSelect}
                value={sortBy}
                onChange={e => setSortBy(e.target.value as SortBy)}
                aria-label="Sort containers by"
              >
                <option value="name">Sort: Name</option>
                <option value="cpu">Sort: CPU</option>
                <option value="memory">Sort: Memory</option>
              </select>
            </div>
            <div style={styles.grid}>
              {running.map(c => <ContainerCard key={c.id} container={c} />)}
            </div>
          </section>

          {stopped.length > 0 && (
            <section>
              <button style={styles.stoppedToggle} onClick={() => setStoppedOpen(o => !o)}>
                <span>{stoppedOpen ? "▾" : "▸"}</span>
                <h2 style={{ ...styles.h2, margin: 0 }}>Stopped ({stopped.length})</h2>
              </button>
              {stoppedOpen && (
                <div style={{ ...styles.grid, opacity: 0.6 }}>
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

const styles: Record<string, React.CSSProperties> = {
  root:          { minHeight: "100vh", display: "flex", flexDirection: "column" },
  header:        { padding: "16px 24px", borderBottom: "1px solid #1e293b", display: "flex", justifyContent: "space-between", alignItems: "center" },
  headerLeft:    { display: "flex", alignItems: "baseline", gap: 12 },
  h1:            { fontSize: "1.25rem", fontWeight: 700 },
  refreshLabel:  { fontSize: "0.75rem", color: "#475569" },
  headerRight:   { display: "flex", alignItems: "center", gap: 8 },
  accountLink:   { background: "transparent", border: "1px solid #334155", color: "#94a3b8", borderRadius: 6, padding: "6px 14px", fontSize: "0.85rem", textDecoration: "none" },
  logoutBtn:     { background: "transparent", border: "1px solid #334155", color: "#94a3b8", borderRadius: 6, padding: "6px 14px", cursor: "pointer", fontSize: "0.85rem" },
  main:          { padding: "24px", display: "flex", flexDirection: "column", gap: 24 },
  sectionHeader: { display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 12 },
  h2:            { fontSize: "0.9rem", fontWeight: 600, color: "#94a3b8", textTransform: "uppercase", letterSpacing: "0.05em" },
  sortSelect:    { background: "#1e293b", border: "1px solid #334155", color: "#94a3b8", borderRadius: 6, padding: "4px 8px", fontSize: "0.8rem", cursor: "pointer" },
  stoppedToggle: { display: "flex", alignItems: "center", gap: 8, background: "none", border: "none", color: "#94a3b8", cursor: "pointer", padding: 0, marginBottom: 12 },
  grid:          { display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(300px, 1fr))", gap: 12 },
  msg:           { padding: "40px 24px", color: "#64748b" },
  err:           { padding: "40px 24px", color: "#dc2626" },
};
