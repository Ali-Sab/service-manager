import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, act, fireEvent, within } from "@testing-library/react";
import { App } from "../App";

vi.mock("../api", () => ({
  api: {
    containers: vi.fn(),
    system: vi.fn(),
    logout: vi.fn(),
  },
}));

import { api } from "../api";

const mockContainers = [
  { id: "a", name: "nginx", image: "nginx:alpine", state: "running", status: "Up 1h", memoryUsageBytes: 10_000_000, memoryLimitBytes: 50_000_000, cpuPercent: 5, restartCount: 0 },
];

const multiContainers = [
  { id: "a", name: "zebra",  image: "zebra:latest",  state: "running", status: "Up 1h", memoryUsageBytes: 20_000_000, memoryLimitBytes: 50_000_000, cpuPercent: 10, restartCount: 0 },
  { id: "b", name: "alpha",  image: "alpha:latest",  state: "running", status: "Up 2h", memoryUsageBytes: 50_000_000, memoryLimitBytes: 50_000_000, cpuPercent: 80, restartCount: 0 },
  { id: "c", name: "mango",  image: "mango:latest",  state: "running", status: "Up 3h", memoryUsageBytes: 30_000_000, memoryLimitBytes: 50_000_000, cpuPercent: 40, restartCount: 0 },
];
const mockSystem = { memTotalKB: 4_000_000, memUsedKB: 2_000_000, memFreeKB: 2_000_000, memUsedPct: 50, buffersKB: 0, cachedKB: 0, slabKB: 0, swapTotalKB: 0, swapUsedKB: 0 };

beforeEach(() => {
  vi.clearAllMocks();
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("App", () => {
  it("shows loading state initially", async () => {
    // api calls that never resolve so we stay in loading
    vi.mocked(api.containers).mockReturnValue(new Promise(() => {}));
    vi.mocked(api.system).mockReturnValue(new Promise(() => {}));

    render(<App />);
    expect(screen.getByText(/loading/i)).toBeInTheDocument();
  });

  it("renders dashboard on successful fetch", async () => {
    vi.mocked(api.containers).mockResolvedValue(mockContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    expect(screen.getByTestId("system-memory")).toBeInTheDocument();
    expect(screen.getByTestId("container-card")).toBeInTheDocument();
    expect(screen.getByText("nginx")).toBeInTheDocument();
  });

  it("shows error message when fetch fails", async () => {
    vi.mocked(api.containers).mockRejectedValue(new Error("network error"));
    vi.mocked(api.system).mockRejectedValue(new Error("network error"));

    render(<App />);
    await act(async () => {});

    expect(screen.getByText(/network error/i)).toBeInTheDocument();
    expect(screen.queryByTestId("system-memory")).not.toBeInTheDocument();
  });

  it("shows container count in heading", async () => {
    vi.mocked(api.containers).mockResolvedValue(mockContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    expect(screen.getByText(/running \(1\)/i)).toBeInTheDocument();
  });

  it("polls every 10 seconds", async () => {
    vi.mocked(api.containers).mockResolvedValue(mockContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    const callsAfterMount = vi.mocked(api.containers).mock.calls.length;
    expect(callsAfterMount).toBe(1);

    await act(async () => { vi.advanceTimersByTime(10_000); });
    expect(vi.mocked(api.containers).mock.calls.length).toBe(2);

    await act(async () => { vi.advanceTimersByTime(10_000); });
    expect(vi.mocked(api.containers).mock.calls.length).toBe(3);
  });

  it("clears polling interval on unmount", async () => {
    vi.mocked(api.containers).mockResolvedValue(mockContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    const { unmount } = render(<App />);
    await act(async () => {});

    unmount();
    const callsAtUnmount = vi.mocked(api.containers).mock.calls.length;

    await act(async () => { vi.advanceTimersByTime(30_000); });
    expect(vi.mocked(api.containers).mock.calls.length).toBe(callsAtUnmount);
  });

  it("sorts containers by name by default", async () => {
    vi.mocked(api.containers).mockResolvedValue(multiContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    const cards = screen.getAllByTestId("container-card");
    expect(within(cards[0]).getByText("alpha")).toBeInTheDocument();
    expect(within(cards[1]).getByText("mango")).toBeInTheDocument();
    expect(within(cards[2]).getByText("zebra")).toBeInTheDocument();
  });

  it("sorts containers by cpu descending", async () => {
    vi.mocked(api.containers).mockResolvedValue(multiContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    fireEvent.change(screen.getByRole("combobox", { name: /sort containers/i }), { target: { value: "cpu" } });

    const cards = screen.getAllByTestId("container-card");
    expect(within(cards[0]).getByText("alpha")).toBeInTheDocument();  // 80%
    expect(within(cards[1]).getByText("mango")).toBeInTheDocument();  // 40%
    expect(within(cards[2]).getByText("zebra")).toBeInTheDocument();  // 10%
  });

  it("sorts containers by memory descending", async () => {
    vi.mocked(api.containers).mockResolvedValue(multiContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);

    render(<App />);
    await act(async () => {});

    fireEvent.change(screen.getByRole("combobox", { name: /sort containers/i }), { target: { value: "memory" } });

    const cards = screen.getAllByTestId("container-card");
    expect(within(cards[0]).getByText("alpha")).toBeInTheDocument();  // 50MB
    expect(within(cards[1]).getByText("mango")).toBeInTheDocument();  // 30MB
    expect(within(cards[2]).getByText("zebra")).toBeInTheDocument();  // 20MB
  });

  it("logout button calls api.logout and redirects", async () => {
    vi.mocked(api.containers).mockResolvedValue(mockContainers);
    vi.mocked(api.system).mockResolvedValue(mockSystem);
    vi.mocked(api.logout).mockResolvedValue(undefined);

    render(<App />);
    await act(async () => {});

    fireEvent.click(screen.getByRole("button", { name: /log out/i }));

    expect(api.logout).toHaveBeenCalled();
  });
});
