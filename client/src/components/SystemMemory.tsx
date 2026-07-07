import type { SystemInfo } from "../types";
import { fmtMB } from "../utils/format";
import { Tooltip } from "./Tooltip";

interface Props {
  info: SystemInfo;
}

const SEGMENTS = [
  { key: "apps",    label: "Apps",    color: "#3b82f6", title: "Memory actively used by processes — cannot be reclaimed by the kernel" },
  { key: "buffers", label: "Buffers", color: "#8b5cf6", title: "Kernel I/O buffer cache for block devices — reclaimable under memory pressure" },
  { key: "cached",  label: "Cached",  color: "#06b6d4", title: "Page cache — file data read from disk, kept in RAM to speed up re-reads, reclaimable" },
  { key: "slab",    label: "Slab",    color: "#f59e0b", title: "Kernel slab allocator — internal kernel data structures (dentries, inodes), mostly reclaimable" },
  { key: "free",    label: "Free",    color: "#1e3a5f", title: "Available memory — genuinely free plus what the kernel can reclaim immediately (MemAvailable)" },
] as const;

export function SystemMemory({ info }: Props) {
  const pct = Math.min(info.memUsedPct, 100);
  const usedColor = pct > 80 ? "#dc2626" : pct > 60 ? "#f59e0b" : "#3b82f6";

  const appsKB = Math.max(0, info.memUsedKB - info.buffersKB - info.cachedKB - info.slabKB);
  const segmentKB: Record<string, number> = {
    apps:    appsKB,
    buffers: info.buffersKB,
    cached:  info.cachedKB,
    slab:    info.slabKB,
    free:    info.memFreeKB,
  };

  const swapPct = info.swapTotalKB > 0
    ? Math.min(info.swapUsedKB / info.swapTotalKB * 100, 100)
    : 0;

  return (
    <div style={styles.card} data-testid="system-memory">
      <div style={styles.title}>Host Memory</div>

      <div style={styles.barTrack}>
        {SEGMENTS.map(({ key, color }) => {
          const w = info.memTotalKB > 0
            ? segmentKB[key] / info.memTotalKB * 100
            : 0;
          return (
            <div key={key} style={{ width: `${w}%`, background: color, height: "100%", transition: "width 0.5s" }} />
          );
        })}
      </div>

      <div style={styles.legend}>
        {SEGMENTS.map(({ key, label, color, title }) => (
          <Tooltip key={key} text={title} style={{ flexDirection: "column", alignItems: "center", gap: 3, cursor: "default" }}>
            <div style={{ ...styles.dot, background: color }} />
            <span style={styles.legendLabel}>{label}</span>
            <span style={styles.legendValue}>{fmtMB(segmentKB[key])}</span>
          </Tooltip>
        ))}
      </div>

      <div style={styles.summary}>
        <span style={{ color: usedColor, fontWeight: 600 }}>{pct.toFixed(1)}% used</span>
        <span style={{ color: "#94a3b8" }}>{fmtMB(info.memTotalKB)} total</span>
      </div>

      {info.swapTotalKB > 0 && (
        <div style={styles.swapSection}>
          <div style={styles.swapHeader}>
            <span style={styles.swapLabel}>Swap</span>
            <span style={styles.swapValue}>
              {fmtMB(info.swapUsedKB)} / {fmtMB(info.swapTotalKB)}
            </span>
          </div>
          <div style={styles.barTrack}>
            <div style={{ width: `${swapPct}%`, background: "#6366f1", height: "100%", transition: "width 0.5s" }} />
          </div>
        </div>
      )}
    </div>
  );
}

const styles: Record<string, React.CSSProperties> = {
  card:         { background: "#1e293b", borderRadius: 8, padding: "16px 20px", display: "flex", flexDirection: "column", gap: 10 },
  title:        { fontWeight: 600, fontSize: "0.9rem", color: "#94a3b8", textTransform: "uppercase", letterSpacing: "0.05em" },
  barTrack:     { height: 10, borderRadius: 5, background: "#334155", overflow: "hidden", display: "flex" },
  legend:       { display: "grid", gridTemplateColumns: "repeat(5, 1fr)", gap: "6px 0" },
  legendItem:   { display: "flex", flexDirection: "column", alignItems: "center", gap: 3 },
  dot:          { width: 8, height: 8, borderRadius: "50%" },
  legendLabel:  { fontSize: "0.7rem", color: "#64748b" },
  legendValue:  { fontSize: "0.75rem", color: "#cbd5e1" },
  summary:      { display: "flex", gap: 16, fontSize: "0.85rem" },
  swapSection:  { display: "flex", flexDirection: "column", gap: 6, paddingTop: 4, borderTop: "1px solid #334155" },
  swapHeader:   { display: "flex", justifyContent: "space-between", fontSize: "0.8rem" },
  swapLabel:    { color: "#94a3b8", fontWeight: 600, fontSize: "0.75rem", textTransform: "uppercase", letterSpacing: "0.05em" },
  swapValue:    { color: "#94a3b8" },
};
