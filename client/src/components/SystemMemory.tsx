import type { SystemInfo } from "../types";
import { fmtMB } from "../utils/format";
import { Tooltip } from "./Tooltip";

interface Props {
  info: SystemInfo;
}

const SEGMENTS = [
  { key: "apps",    label: "Apps",    color: "var(--chart-apps)",    title: "Memory in use that the kernel cannot make available — processes and non-reclaimable kernel memory" },
  { key: "buffers", label: "Buffers", color: "var(--chart-buffers)", title: "Kernel I/O buffer cache for block devices — reclaimable under memory pressure" },
  { key: "cached",  label: "Cached",  color: "var(--chart-cached)",  title: "Page cache — file data read from disk, kept in RAM to speed up re-reads, reclaimable" },
  { key: "slab",    label: "Slab",    color: "var(--chart-slab)",    title: "Kernel slab allocator — internal kernel data structures (dentries, inodes), mostly reclaimable" },
  { key: "free",    label: "Free",    color: "var(--chart-free)",    title: "Available memory — genuinely free plus what the kernel can reclaim immediately (MemAvailable)" },
] as const;

// The bar splits MemTotal into in-use memory and MemAvailable. Buffers, Cached
// and Slab are shown in the legend as details of reclaimable memory; adding
// them to the bar would count them twice because MemAvailable already includes
// the reclaimable part.
const BAR_KEYS = ["apps", "free"] as const;

export function SystemMemory({ info }: Props) {
  const pct = Math.min(info.memUsedPct, 100);
  const level = pct > 80 ? "is-critical" : pct > 60 ? "is-high" : "is-normal";

  // memUsedKB is MemTotal - MemAvailable, so it is already the in-use part.
  const appsKB = Math.max(0, info.memUsedKB);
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
    <div className="card system-memory" data-testid="system-memory">
      <div className="section-title">Host Memory</div>

      <div className="meter">
        {BAR_KEYS.map((key) => {
          const seg = SEGMENTS.find((s) => s.key === key)!;
          const w = info.memTotalKB > 0
            ? segmentKB[key] / info.memTotalKB * 100
            : 0;
          return (
            <div key={key} className="meter-fill" style={{ width: `${w}%`, background: seg.color }} />
          );
        })}
      </div>

      <div className="legend">
        {SEGMENTS.map(({ key, label, color, title }) => (
          <Tooltip key={key} text={title} style={{ flexDirection: "column", alignItems: "center", gap: 3, cursor: "default" }}>
            <div className="legend-dot" style={{ background: color }} />
            <span className="legend-label">{label}</span>
            <span className="legend-value" data-testid={`segment-${key}`}>{fmtMB(segmentKB[key])}</span>
          </Tooltip>
        ))}
      </div>

      <div className="summary">
        <span className={`mem-used ${level}`}>{pct.toFixed(1)}% used</span>
        <span className="summary-total">{fmtMB(info.memTotalKB)} total</span>
      </div>

      {info.swapTotalKB > 0 && (
        <div className="swap-section">
          <div className="swap-header">
            <span className="swap-label">Swap</span>
            <span className="swap-value">
              {fmtMB(info.swapUsedKB)} / {fmtMB(info.swapTotalKB)}
            </span>
          </div>
          <div className="meter">
            <div className="meter-fill" style={{ width: `${swapPct}%`, background: "var(--accent)" }} />
          </div>
        </div>
      )}
    </div>
  );
}
