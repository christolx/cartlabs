import { describe, expect, it } from "vitest";
import {
  countByStatus,
  hasSellableVariant,
  isSellableVariant,
  lowestPrice,
  priceRange,
  totalStock,
} from "./products";

const variants = [
  { priceMinor: 30_000, stock: 2, active: true },
  { priceMinor: 10_000, stock: 0, active: true },
  { priceMinor: 20_000, stock: 5, active: false },
];

describe("totalStock", () => {
  it("sums stock across all variants", () => {
    expect(totalStock({ variants })).toBe(7);
    expect(totalStock({ variants: [] })).toBe(0);
  });
});

describe("priceRange", () => {
  it("returns the lowest and highest price", () => {
    expect(priceRange({ variants })).toEqual({ min: 10_000, max: 30_000 });
  });

  it("returns infinities without variants", () => {
    expect(priceRange({ variants: [] })).toEqual({
      min: Infinity,
      max: -Infinity,
    });
  });
});

describe("lowestPrice", () => {
  it("returns the lowest price or null", () => {
    expect(lowestPrice({ variants })).toBe(10_000);
    expect(lowestPrice({ variants: [] })).toBeNull();
  });
});

describe("isSellableVariant", () => {
  it("requires an active variant with stock", () => {
    expect(variants.map(isSellableVariant)).toEqual([true, false, false]);
  });
});

describe("hasSellableVariant", () => {
  it("checks for at least one sellable variant", () => {
    expect(hasSellableVariant({ variants })).toBe(true);
    expect(hasSellableVariant({ variants: variants.slice(1) })).toBe(false);
  });
});

describe("countByStatus", () => {
  it("counts items per status in first-seen order", () => {
    const counts = countByStatus([
      { status: "draft" },
      { status: "published" },
      { status: "draft" },
    ]);
    expect(counts).toEqual({ draft: 2, published: 1 });
    expect(Object.keys(counts)).toEqual(["draft", "published"]);
    expect(countByStatus([])).toEqual({});
  });
});
