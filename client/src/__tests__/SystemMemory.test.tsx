import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { SystemMemory } from "../components/SystemMemory";
import type { SystemInfo } from "../types";

const base: SystemInfo = {
  memTotalKB: 4 * 1024 * 1024,
  memUsedKB: 2 * 1024 * 1024,
  memFreeKB: 2 * 1024 * 1024,
  memUsedPct: 50,
  buffersKB: 0,
  cachedKB: 0,
  slabKB: 0,
  swapTotalKB: 0,
  swapUsedKB: 0,
};

describe("SystemMemory", () => {
  it("renders host memory heading", () => {
    render(<SystemMemory info={base} />);
    expect(screen.getByText(/host memory/i)).toBeInTheDocument();
  });

  it("displays the percentage", () => {
    render(<SystemMemory info={base} />);
    expect(screen.getByText("50.0% used")).toBeInTheDocument();
  });

  it("summary text is normal when usage is below 60%", () => {
    render(<SystemMemory info={{ ...base, memUsedPct: 40 }} />);
    const span = screen.getByText("40.0% used");
    expect(span).toHaveClass("mem-used", "is-normal");
  });

  it("summary text is high when usage is between 60% and 80%", () => {
    render(<SystemMemory info={{ ...base, memUsedPct: 70 }} />);
    const span = screen.getByText("70.0% used");
    expect(span).toHaveClass("mem-used", "is-high");
  });

  it("summary text is critical when usage exceeds 80%", () => {
    render(<SystemMemory info={{ ...base, memUsedPct: 85 }} />);
    const span = screen.getByText("85.0% used");
    expect(span).toHaveClass("mem-used", "is-critical");
  });

  it("percentage is clamped at 100% when usage exceeds 100%", () => {
    render(<SystemMemory info={{ ...base, memUsedPct: 120 }} />);
    expect(screen.getByText("100.0% used")).toBeInTheDocument();
  });

  it("shows breakdown legend labels", () => {
    render(<SystemMemory info={base} />);
    expect(screen.getByText("Apps")).toBeInTheDocument();
    expect(screen.getByText("Buffers")).toBeInTheDocument();
    expect(screen.getByText("Cached")).toBeInTheDocument();
    expect(screen.getByText("Slab")).toBeInTheDocument();
    expect(screen.getByText("Free")).toBeInTheDocument();
  });

  it("does not show swap section when swapTotalKB is 0", () => {
    render(<SystemMemory info={base} />);
    expect(screen.queryByText(/swap/i)).not.toBeInTheDocument();
  });

  it("shows swap section when swapTotalKB is non-zero", () => {
    render(<SystemMemory info={{ ...base, swapTotalKB: 1_048_576, swapUsedKB: 524_288 }} />);
    expect(screen.getByText(/swap/i)).toBeInTheDocument();
  });
});
