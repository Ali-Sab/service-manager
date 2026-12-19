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
    <div className="card container-card" data-testid="container-card">
      <div className="container-card-head">
        <span className="container-name">{container.name}</span>
        <div className="badges">
          {restarts > 0 && (
            <Tooltip text={`Restarted ${restarts} time${restarts === 1 ? "" : "s"} — high counts indicate crashes or misconfiguration`}>
              <span className={`badge ${restarts >= 5 ? "badge-danger" : "badge-warn"}`}>
                ↺ {restarts}
              </span>
            </Tooltip>
          )}
          <span className={`badge ${isRunning ? "badge-running" : "badge-stopped"}`}>
            {container.state}
          </span>
        </div>
      </div>
      <div className="container-image">{container.image}</div>
      <div className="container-status">{container.status}</div>
      {isRunning && container.memoryLimitBytes > 0 && (
        <div className="metric-row">
          <Tooltip text="RSS memory in use vs. the container's memory limit">
            <span className="metric-label">MEM</span>
          </Tooltip>
          <div className="meter">
            <div className="meter-fill" style={{ width: `${Math.max(0, Math.min(memPct, 100))}%`, background: barColor(memPct, [[80, "var(--meter-danger)"], [0, "var(--chart-apps)"]]) }} />
          </div>
          <span className="metric-value">
            {fmtBytes(container.memoryUsageBytes)} / {fmtBytes(container.memoryLimitBytes)}
          </span>
        </div>
      )}
      {isRunning && (
        <div className="metric-row">
          <Tooltip text="CPU usage since the last poll — calculated the same way as docker stats">
            <span className="metric-label">CPU</span>
          </Tooltip>
          <div className="meter">
            <div className="meter-fill" style={{ width: `${Math.max(0, Math.min(cpuPct, 100))}%`, background: barColor(cpuPct, [[80, "var(--meter-danger)"], [50, "var(--meter-warn)"], [0, "var(--chart-apps)"]]) }} />
          </div>
          <span className="metric-value">{Math.max(0, cpuPct).toFixed(1)}%</span>
        </div>
      )}
    </div>
  );
}
