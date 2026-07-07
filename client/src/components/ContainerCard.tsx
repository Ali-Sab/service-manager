import type { ContainerInfo } from "../types";
import { fmtBytes } from "../utils/format";
import { Tooltip } from "./Tooltip";

interface Props {
  container: ContainerInfo;
}

function barColor(pct: number, thresholds: [number, string][]): string {
  for (const [threshold, color] of thresholds) {
    if (pct > threshold) return color;
  }
  return thresholds[thresholds.length - 1][1];
}

export function ContainerCard({ container }: Props) {
  const isRunning = container.state === "running";
  const memPct =
    container.memoryLimitBytes > 0
      ? (container.memoryUsageBytes / container.memoryLimitBytes) * 100
      : 0;
  const cpuPct = container.cpuPercent;
  const restarts = container.restartCount;

  return (
    <div style={styles.card} data-testid="container-card">
      <div style={styles.header}>
        <span style={styles.name}>{container.name}</span>
        <div style={styles.badges}>
          {restarts > 0 && (
            <Tooltip text={`Restarted ${restarts} time${restarts === 1 ? "" : "s"} — high counts indicate crashes or misconfiguration`}>
              <span style={{ ...styles.restartBadge, color: restarts >= 5 ? "#dc2626" : "#f59e0b" }}>
                ↺ {restarts}
              </span>
            </Tooltip>
          )}
          <span style={{ ...styles.badge, background: isRunning ? "#16a34a" : "#6b7280" }}>
            {container.state}
          </span>
        </div>
      </div>
      <div style={styles.image}>{container.image}</div>
      <div style={styles.statusText}>{container.status}</div>
      {isRunning && container.memoryLimitBytes > 0 && (
        <div style={styles.metricRow}>
          <Tooltip text="RSS memory in use vs. the container's memory limit">
            <span style={styles.metricLabel}>MEM</span>
          </Tooltip>
          <div style={styles.barTrack}>
            <div style={{ ...styles.barFill, width: `${Math.max(0, Math.min(memPct, 100))}%`, background: barColor(memPct, [[80, "#dc2626"], [0, "#3b82f6"]]) }} />
          </div>
          <span style={styles.metricValue}>
            {fmtBytes(container.memoryUsageBytes)} / {fmtBytes(container.memoryLimitBytes)}
          </span>
        </div>
      )}
      {isRunning && (
        <div style={styles.metricRow}>
          <Tooltip text="CPU usage since the last poll — calculated the same way as docker stats">
            <span style={styles.metricLabel}>CPU</span>
          </Tooltip>
          <div style={styles.barTrack}>
            <div style={{ ...styles.barFill, width: `${Math.max(0, Math.min(cpuPct, 100))}%`, background: barColor(cpuPct, [[80, "#dc2626"], [50, "#f59e0b"], [0, "#3b82f6"]]) }} />
          </div>
          <span style={styles.metricValue}>{Math.max(0, cpuPct).toFixed(1)}%</span>
        </div>
      )}
    </div>
  );
}

const styles: Record<string, React.CSSProperties> = {
  card:         { background: "#1e293b", borderRadius: 8, padding: "16px 20px", display: "flex", flexDirection: "column", gap: 6 },
  header:       { display: "flex", justifyContent: "space-between", alignItems: "center" },
  name:         { fontWeight: 600, fontSize: "1rem" },
  badges:       { display: "flex", alignItems: "center", gap: 6 },
  badge:        { fontSize: "0.7rem", fontWeight: 600, padding: "2px 8px", borderRadius: 99, color: "#fff", textTransform: "uppercase" },
  restartBadge: { fontSize: "0.75rem", fontWeight: 600 },
  image:        { fontSize: "0.8rem", color: "#94a3b8" },
  statusText:   { fontSize: "0.8rem", color: "#64748b" },
  metricRow:    { marginTop: 4, display: "grid", gridTemplateColumns: "32px 1fr auto", alignItems: "center", gap: 6 },
  metricLabel:  { fontSize: "0.65rem", fontWeight: 700, color: "#475569", textTransform: "uppercase", letterSpacing: "0.05em" },
  barTrack:     { height: 6, borderRadius: 3, background: "#334155", overflow: "hidden" },
  barFill:      { height: "100%", borderRadius: 3, transition: "width 0.3s" },
  metricValue:  { fontSize: "0.75rem", color: "#94a3b8", textAlign: "right", whiteSpace: "nowrap" },
};
