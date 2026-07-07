import { describe, it, expect } from "vitest";
import { fmtBytes, fmtMB } from "../utils/format";

describe("fmtBytes", () => {
  it("returns em-dash for 0", () => {
    expect(fmtBytes(0)).toBe("—");
  });

  it("formats sub-MB values as KB", () => {
    expect(fmtBytes(512)).toBe("0.5 KB");
    expect(fmtBytes(1024)).toBe("1.0 KB");
  });

  it("formats MB values", () => {
    expect(fmtBytes(1.5 * 1024 * 1024)).toBe("1.5 MB");
    expect(fmtBytes(10 * 1024 * 1024)).toBe("10.0 MB");
  });
});

describe("fmtMB", () => {
  it("converts KB to MB rounded to 0 decimals", () => {
    expect(fmtMB(1024)).toBe("1 MB");
    expect(fmtMB(2048)).toBe("2 MB");
    expect(fmtMB(1536)).toBe("2 MB");
  });
});
