import { describe, expect, it } from "vitest";
import {
  buildCatalogQuery,
  parseCatalogSearch,
  parseNonNegativeInteger,
} from "./catalog-query";

describe("parseNonNegativeInteger", () => {
  it("uses the fallback for missing values", () => {
    expect(parseNonNegativeInteger(undefined, 1)).toBe(1);
    expect(parseNonNegativeInteger("", 0)).toBe(0);
  });

  it("parses non-negative integers", () => {
    expect(parseNonNegativeInteger("0", 1)).toBe(0);
    expect(parseNonNegativeInteger("250000", 0)).toBe(250000);
  });

  it("returns NaN for malformed values", () => {
    for (const value of ["-1", "1.5", "abc", "1e400"])
      expect(parseNonNegativeInteger(value, 0)).toBeNaN();
  });
});

describe("parseCatalogSearch", () => {
  it("defaults to the first page without price bounds", () => {
    expect(parseCatalogSearch({})).toEqual({
      minPrice: 0,
      maxPrice: undefined,
      page: 1,
      invalid: false,
    });
  });

  it.each([
    [{ minPrice: "x" }],
    [{ page: "0" }],
    [{ page: "two" }],
    [{ maxPrice: "-5" }],
    [{ minPrice: "500", maxPrice: "100" }],
  ])("flags invalid filters %j", (filters) => {
    expect(parseCatalogSearch(filters).invalid).toBe(true);
  });

  it("accepts an equal price range", () => {
    expect(
      parseCatalogSearch({ minPrice: "100", maxPrice: "100", page: "2" }),
    ).toEqual({ minPrice: 100, maxPrice: 100, page: 2, invalid: false });
  });
});

describe("buildCatalogQuery", () => {
  it("puts base params first and adds set filters in order", () => {
    const filters = {
      q: "  lamp ",
      category: "home",
      minPrice: "100",
      maxPrice: "900",
      inStock: "true",
      page: "3",
    };
    const query = buildCatalogQuery(
      { store: "north", pageSize: "20" },
      filters,
      parseCatalogSearch(filters),
    );
    expect(query.toString()).toBe(
      "store=north&pageSize=20&q=lamp&category=home&minPrice=100&maxPrice=900&inStock=true&page=3",
    );
  });

  it("omits defaults and malformed numbers", () => {
    const filters = {
      q: "   ",
      minPrice: "0",
      maxPrice: "x",
      inStock: "false",
      page: "y",
    };
    const query = buildCatalogQuery(
      { pageSize: "8" },
      filters,
      parseCatalogSearch(filters),
    );
    expect(query.toString()).toBe("pageSize=8");
  });
});
