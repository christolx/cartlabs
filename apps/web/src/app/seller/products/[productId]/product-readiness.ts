import type { components } from "@/lib/api/schema";
import { plural } from "@/lib/format";
import { hasSellableVariant } from "@/lib/products";

type Product = components["schemas"]["ProductDetail"];

export type ReadinessItem = {
  href: string;
  label: string;
  detail: string;
  complete: boolean;
};

/** Publication checklist for the seller product editor. */
export function productReadiness(
  product: Pick<Product, "status" | "variants" | "images">,
) {
  const hasStock = hasSellableVariant(product);
  const canPublish =
    (product.status === "draft" || product.status === "archived") &&
    hasStock &&
    product.images.length > 0;
  const items: ReadinessItem[] = [
    {
      href: "#identity",
      label: "Product details",
      detail: "Category, name, URL, description",
      complete: true,
    },
    {
      href: "#variants",
      label: "In-stock variant",
      detail: hasStock
        ? `${product.variants.length} ${plural(product.variants.length, "variant")} ready`
        : "Add active stock before publishing",
      complete: hasStock,
    },
    {
      href: "#media",
      label: "Product image",
      detail: product.images.length
        ? `${product.images.length} of 8 images uploaded`
        : "Upload at least one image",
      complete: product.images.length > 0,
    },
  ];
  return { canPublish, items };
}
