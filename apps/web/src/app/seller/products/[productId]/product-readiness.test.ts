import { describe, expect, it } from "vitest";
import type { components } from "@/lib/api/schema";
import { productReadiness } from "./product-readiness";

type Product = components["schemas"]["ProductDetail"];
type Variant = Product["variants"][number];
type Image = Product["images"][number];

function product(
  status: Product["status"],
  variants: Pick<Variant, "active" | "stock">[],
  imageCount: number,
) {
  return {
    status,
    variants: variants as Variant[],
    images: Array.from({ length: imageCount }, () => ({}) as Image),
  };
}

describe("productReadiness", () => {
  it("allows publishing a stocked draft with an image", () => {
    const result = productReadiness(
      product("draft", [{ active: true, stock: 3 }], 1),
    );
    expect(result.canPublish).toBe(true);
    expect(result.items).toEqual([
      {
        href: "#identity",
        label: "Product details",
        detail: "Category, name, URL, description",
        complete: true,
      },
      {
        href: "#variants",
        label: "In-stock variant",
        detail: "1 variant ready",
        complete: true,
      },
      {
        href: "#media",
        label: "Product image",
        detail: "1 of 8 images uploaded",
        complete: true,
      },
    ]);
  });

  it("counts every variant once stock is available", () => {
    const { items } = productReadiness(
      product(
        "archived",
        [
          { active: true, stock: 1 },
          { active: false, stock: 4 },
        ],
        2,
      ),
    );
    expect(items[1].detail).toBe("2 variants ready");
  });

  it("blocks publishing without sellable stock or images", () => {
    const result = productReadiness(
      product("draft", [{ active: false, stock: 5 }], 0),
    );
    expect(result.canPublish).toBe(false);
    expect(result.items.slice(1)).toEqual([
      expect.objectContaining({
        detail: "Add active stock before publishing",
        complete: false,
      }),
      expect.objectContaining({
        detail: "Upload at least one image",
        complete: false,
      }),
    ]);
  });

  it.each(["published", "suspended"] as const)(
    "does not offer publishing for %s products",
    (status) => {
      expect(
        productReadiness(product(status, [{ active: true, stock: 1 }], 1))
          .canPublish,
      ).toBe(false);
    },
  );
});
