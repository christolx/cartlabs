import { describe, expect, it } from "vitest";
import { formatDate, formatMoney, humanize, plural } from "./format";

describe("formatMoney", () => {
  it("formats whole currency amounts with the id-ID locale", () => {
    expect(formatMoney(125000, "IDR")).toBe("Rp 125.000");
    expect(formatMoney(0, "IDR")).toBe("Rp 0");
  });

  it("drops fractional digits", () => {
    expect(formatMoney(1250.6, "USD")).toBe("US$1.251");
  });
});

describe("formatDate", () => {
  const value = new Date(2026, 7, 31, 14, 5).toISOString();

  it("formats date and time by default", () => {
    expect(formatDate(value)).toBe("31 Agu 2026, 14.05");
  });

  it("formats date only when requested", () => {
    expect(formatDate(value, "date")).toBe("31 Agu 2026");
  });
});

describe("humanize", () => {
  it("replaces every underscore with a space", () => {
    expect(humanize("ready_to_ship")).toBe("ready to ship");
    expect(humanize("paid")).toBe("paid");
  });
});

describe("plural", () => {
  it("uses the singular form only for exactly one", () => {
    expect(plural(1, "item")).toBe("item");
    expect(plural(0, "item")).toBe("items");
    expect(plural(2, "item")).toBe("items");
  });

  it("accepts an explicit plural form", () => {
    expect(plural(2, "category", "categories")).toBe("categories");
    expect(plural(1, "category", "categories")).toBe("category");
  });
});
