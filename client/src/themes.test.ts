import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FAMILY_THEMES, lastSchemeFor, schemeTheme } from "./themes";
import type { ThemeFamily } from "./themes";

const ALL_THEMES = Object.entries(FAMILY_THEMES).flatMap(([family, theme]) =>
  Object.keys(theme.schemes).map((scheme) => `${family}-${scheme}`),
);

const FIRST_SCHEME: Record<ThemeFamily, string> = {
  aurora: `aurora-${Object.keys(FAMILY_THEMES.aurora.schemes)[0]}`,
  paper: `paper-${Object.keys(FAMILY_THEMES.paper.schemes)[0]}`,
};

/* jsdom has no matchMedia. Return only the fields a real MediaQueryList
   has, and answer the one query the theme code asks. */
function mockMatchMedia(prefersLight: boolean): void {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: query.includes("light") ? prefersLight : !prefersLight,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })) as unknown as typeof window.matchMedia;
}

/* Re-evaluate themes.ts so its module-load readTheme/applyTheme run again
   against the localStorage and matchMedia of the current test. */
async function loadThemes(): Promise<typeof import("./themes")> {
  vi.resetModules();
  return import("./themes");
}

function expectApplied(theme: string): void {
  const [family, scheme] = theme.split("-");
  expect(document.documentElement.dataset.theme).toBe(family);
  expect(document.documentElement.dataset.scheme).toBe(scheme);
}

beforeEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.theme;
  delete document.documentElement.dataset.scheme;
});

afterEach(() => {
  localStorage.clear();
  delete (window as { matchMedia?: unknown }).matchMedia;
  vi.restoreAllMocks();
});

describe("schemeTheme", () => {
  it("reads the family from the theme id", () => {
    expect(schemeTheme("aurora-nebula")).toBe("aurora");
    expect(schemeTheme("paper-ochre")).toBe("paper");
  });

  it("treats an unknown family as aurora", () => {
    expect(schemeTheme("neon-glow")).toBe("aurora");
    expect(schemeTheme("constructor")).toBe("aurora");
  });
});

describe("readTheme at module load", () => {
  it("uses a stored known theme", async () => {
    localStorage.setItem("theme", "paper-forest");
    mockMatchMedia(false);
    await loadThemes();
    expectApplied("paper-forest");
  });

  it.each(ALL_THEMES)("accepts the stored theme %s", async (theme) => {
    localStorage.setItem("theme", theme);
    mockMatchMedia(false);
    await loadThemes();
    expectApplied(theme);
  });

  it.each(["", "constructor", "paper-nope"])(
    'ignores the stored junk value "%s"',
    async (junk) => {
      localStorage.setItem("theme", junk);
      mockMatchMedia(true);
      await loadThemes();
      expectApplied("paper-violet");
    },
  );

  it("uses a light preference when nothing is stored", async () => {
    mockMatchMedia(true);
    await loadThemes();
    expectApplied("paper-violet");
  });

  it("uses a dark preference when nothing is stored", async () => {
    mockMatchMedia(false);
    await loadThemes();
    expectApplied("aurora-nebula");
  });

  it("uses a light preference for an unknown stored value", async () => {
    localStorage.setItem("theme", "paper-nope");
    mockMatchMedia(true);
    await loadThemes();
    expectApplied("paper-violet");
  });

  it("uses a dark preference for an unknown stored value", async () => {
    localStorage.setItem("theme", "aurora-nope");
    mockMatchMedia(false);
    await loadThemes();
    expectApplied("aurora-nebula");
  });
});

describe("lastSchemeFor", () => {
  it("keeps the current scheme when it belongs to the family", () => {
    expect(lastSchemeFor("paper", "paper-ochre")).toBe("paper-ochre");
  });

  it("prefers the current scheme over a remembered one", () => {
    localStorage.setItem("theme-aurora", "aurora-ice");
    expect(lastSchemeFor("aurora", "aurora-ember")).toBe("aurora-ember");
  });

  it("uses the remembered scheme of that family", () => {
    localStorage.setItem("theme-paper", "paper-plum");
    expect(lastSchemeFor("paper", "aurora-ice")).toBe("paper-plum");
  });

  it("ignores a remembered scheme of another family", () => {
    localStorage.setItem("theme-paper", "aurora-ice");
    expect(lastSchemeFor("paper", "aurora-nebula")).toBe(FIRST_SCHEME.paper);
  });

  it("ignores an unknown remembered scheme", () => {
    localStorage.setItem("theme-paper", "paper-nope");
    expect(lastSchemeFor("paper", "aurora-nebula")).toBe(FIRST_SCHEME.paper);
  });

  it.each(["aurora", "paper"] as ThemeFamily[])(
    "falls back to the first %s scheme",
    (family) => {
      const other = family === "paper" ? "aurora-nebula" : "paper-violet";
      expect(lastSchemeFor(family, other)).toBe(FIRST_SCHEME[family]);
    },
  );
});

describe("useTheme", () => {
  it("applies and persists the stored theme on mount", async () => {
    localStorage.setItem("theme", "paper-harbor");
    mockMatchMedia(false);
    const { useTheme } = await loadThemes();
    const { result } = renderHook(() => useTheme());

    expect(result.current.theme).toBe("paper-harbor");
    expectApplied("paper-harbor");
    expect(localStorage.getItem("theme")).toBe("paper-harbor");
  });

  it("setTheme updates the attributes and both storage keys", async () => {
    mockMatchMedia(false);
    const { useTheme } = await loadThemes();
    const { result } = renderHook(() => useTheme());

    act(() => {
      result.current.setTheme("paper-ochre");
    });

    expect(result.current.theme).toBe("paper-ochre");
    expectApplied("paper-ochre");
    expect(localStorage.getItem("theme-paper")).toBe("paper-ochre");
    expect(localStorage.getItem("theme")).toBe("paper-ochre");
  });

  it("keeps one remembered scheme per family", async () => {
    mockMatchMedia(false);
    const { useTheme } = await loadThemes();
    const { result } = renderHook(() => useTheme());

    act(() => {
      result.current.setTheme("paper-forest");
    });
    act(() => {
      result.current.setTheme("aurora-tide");
    });

    expectApplied("aurora-tide");
    expect(localStorage.getItem("theme-paper")).toBe("paper-forest");
    expect(localStorage.getItem("theme-aurora")).toBe("aurora-tide");
    expect(localStorage.getItem("theme")).toBe("aurora-tide");
  });
});
