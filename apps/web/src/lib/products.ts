import type { components } from "@/lib/api/schema";

type Variant = components["schemas"]["Variant"];
type WithVariants<V extends keyof Variant> = {
  variants: readonly Pick<Variant, V>[];
};

/** Units across every variant, active or not. */
export function totalStock(product: WithVariants<"stock">) {
  return product.variants.reduce((total, variant) => total + variant.stock, 0);
}

/** Lowest and highest variant price. Both are infinite when there are no variants. */
export function priceRange(product: WithVariants<"priceMinor">) {
  const prices = product.variants.map((variant) => variant.priceMinor);
  return { min: Math.min(...prices), max: Math.max(...prices) };
}

/** Lowest variant price, or null when there are no variants. */
export function lowestPrice(product: WithVariants<"priceMinor">) {
  return product.variants.reduce<number | null>(
    (value, variant) =>
      value === null || variant.priceMinor < value ? variant.priceMinor : value,
    null,
  );
}

/** A variant buyers can add to cart: active with stock on hand. */
export function isSellableVariant(variant: Pick<Variant, "active" | "stock">) {
  return variant.active && variant.stock > 0;
}

export function hasSellableVariant(product: WithVariants<"active" | "stock">) {
  return product.variants.some(isSellableVariant);
}

/** Number of items per status, keyed in first-seen order. */
export function countByStatus(items: readonly { status: string }[]) {
  return items.reduce<Record<string, number>>(
    (totals, item) => ({
      ...totals,
      [item.status]: (totals[item.status] ?? 0) + 1,
    }),
    {},
  );
}
