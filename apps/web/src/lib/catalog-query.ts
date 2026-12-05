/** Raw catalog filters as they arrive in page search params. */
export type CatalogSearch = {
  q?: string;
  category?: string;
  minPrice?: string;
  maxPrice?: string;
  inStock?: string;
  page?: string;
};

/** Parses a non-negative integer; empty uses `fallback`, anything else invalid is NaN. */
export function parseNonNegativeInteger(
  value: string | undefined,
  fallback: number,
) {
  if (!value) return fallback;
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) && parsed >= 0 ? parsed : Number.NaN;
}

export type ParsedCatalogSearch = {
  minPrice: number;
  maxPrice: number | undefined;
  page: number;
  /** True when a number is malformed, page is below 1, or max is below min. */
  invalid: boolean;
};

export function parseCatalogSearch(
  filters: CatalogSearch,
): ParsedCatalogSearch {
  const minPrice = parseNonNegativeInteger(filters.minPrice, 0);
  const maxPrice = filters.maxPrice
    ? parseNonNegativeInteger(filters.maxPrice, 0)
    : undefined;
  const page = parseNonNegativeInteger(filters.page, 1);
  const invalid =
    Number.isNaN(minPrice) ||
    Number.isNaN(page) ||
    page < 1 ||
    (maxPrice !== undefined && (Number.isNaN(maxPrice) || maxPrice < minPrice));
  return { minPrice, maxPrice, page, invalid };
}

/**
 * Builds the `/catalog/products` query: `base` params first, then the filters
 * that are set. Malformed numbers are left out.
 */
export function buildCatalogQuery(
  base: Record<string, string>,
  filters: CatalogSearch,
  { minPrice, maxPrice, page }: ParsedCatalogSearch,
) {
  const query = new URLSearchParams(base);
  if (filters.q?.trim()) query.set("q", filters.q.trim());
  if (filters.category) query.set("category", filters.category);
  if (minPrice > 0) query.set("minPrice", String(minPrice));
  if (maxPrice !== undefined && !Number.isNaN(maxPrice))
    query.set("maxPrice", String(maxPrice));
  if (filters.inStock === "true") query.set("inStock", "true");
  if (page > 1) query.set("page", String(page));
  return query;
}
