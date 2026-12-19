import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { ContainerCard } from "../components/ContainerCard";
import type { ContainerInfo } from "../types";

const base: ContainerInfo = {
  id: "abc",
  name: "nginx",
  image: "nginx:alpine",
  state: "running",
  status: "Up 2 hours",
  memoryUsageBytes: 10 * 1024 * 1024,
  memoryLimitBytes: 32 * 1024 * 1024,
  cpuPercent: 5,
  restartCount: 0,
};

describe("ContainerCard", () => {
  it("renders container name", () => {
    render(<ContainerCard container={base} />);
    expect(screen.getByText("nginx")).toBeInTheDocument();
  });

  it("shows running badge for running container", () => {
    render(<ContainerCard container={base} />);
    expect(screen.getByText("running")).toBeInTheDocument();
  });

  it("shows memory label for running container with limit", () => {
    render(<ContainerCard container={base} />);
    expect(screen.getByText(/MB \/ /)).toBeInTheDocument();
  });

  it("shows stopped badge for exited container", () => {
    const stopped: ContainerInfo = { ...base, state: "exited", status: "Exited (0) 1m ago", memoryUsageBytes: 0, memoryLimitBytes: 0 };
    render(<ContainerCard container={stopped} />);
    expect(screen.getByText("exited")).toBeInTheDocument();
  });

  it("hides memory bar when container is stopped", () => {
    const stopped: ContainerInfo = { ...base, state: "exited", memoryUsageBytes: 0, memoryLimitBytes: 0 };
    render(<ContainerCard container={stopped} />);
    expect(screen.queryByText(/MB \/ /)).not.toBeInTheDocument();
  });

  it("hides memory bar when limit is 0", () => {
    const noLimit: ContainerInfo = { ...base, memoryLimitBytes: 0 };
    render(<ContainerCard container={noLimit} />);
    expect(screen.queryByText(/MB \/ /)).not.toBeInTheDocument();
  });

  it("shows memory bar in red when usage is above 80%", () => {
    const highMem: ContainerInfo = {
      ...base,
      memoryUsageBytes: 90 * 1024 * 1024,
      memoryLimitBytes: 100 * 1024 * 1024,
    };
    const { container } = render(<ContainerCard container={highMem} />);
    const bars = container.querySelectorAll<HTMLElement>('[style*="width"]');
    expect(bars[0]?.style.background).toBe("var(--meter-danger)");
  });

  it("shows cpu bar for running container", () => {
    const { container } = render(<ContainerCard container={{ ...base, cpuPercent: 30 }} />);
    expect(screen.getByText("CPU")).toBeInTheDocument();
    const bars = container.querySelectorAll<HTMLElement>('[style*="width"]');
    expect(bars.length).toBeGreaterThanOrEqual(2);
  });

  it("shows cpu bar in amber when cpu is above 50%", () => {
    const { container } = render(<ContainerCard container={{ ...base, cpuPercent: 60 }} />);
    const bars = container.querySelectorAll<HTMLElement>('[style*="width"]');
    const cpuBar = bars[1];
    expect(cpuBar?.style.background).toBe("var(--meter-warn)");
  });

  it("shows cpu bar in red when cpu is above 80%", () => {
    const { container } = render(<ContainerCard container={{ ...base, cpuPercent: 90 }} />);
    const bars = container.querySelectorAll<HTMLElement>('[style*="width"]');
    const cpuBar = bars[1];
    expect(cpuBar?.style.background).toBe("var(--meter-danger)");
  });

  it("does not show restart badge when restartCount is 0", () => {
    render(<ContainerCard container={{ ...base, restartCount: 0 }} />);
    expect(screen.queryByText(/↺/)).not.toBeInTheDocument();
  });

  it("shows amber restart badge when restartCount is between 1 and 4", () => {
    render(<ContainerCard container={{ ...base, restartCount: 3 }} />);
    const badge = screen.getByText("↺ 3");
    expect(badge).toBeInTheDocument();
    expect(badge).toHaveClass("badge", "badge-warn");
  });

  it("shows red restart badge when restartCount is 5 or more", () => {
    render(<ContainerCard container={{ ...base, restartCount: 5 }} />);
    const badge = screen.getByText("↺ 5");
    expect(badge).toBeInTheDocument();
    expect(badge).toHaveClass("badge", "badge-danger");
  });
});
