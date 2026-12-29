"use client";

import { useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import type { components } from "@/lib/api/schema";
import { errorMessage } from "@/lib/api/browser";
import { useSession } from "@/components/session-provider";
import { formatMoney, plural } from "@/lib/format";
import { isSellableVariant } from "@/lib/products";
import { announceCartQuantity } from "@/lib/cart-events";

type Product = components["schemas"]["ProductDetail"];
type Cart = components["schemas"]["Cart"];

export function AddToCart({ product }: { product: Product }) {
  const [variantId, setVariantId] = useState(
    () => product.variants.find(isSellableVariant)?.id ?? "",
  );
  const selected = product.variants.find((variant) => variant.id === variantId);
  const [quantity, setQuantity] = useState(1);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [added, setAdded] = useState(false);
  const { status, user, request } = useSession();
  const router = useRouter();
  const pathname = usePathname();

  async function add() {
    setMessage("");
    setAdded(false);
    if (status !== "authenticated") {
      router.push(`/login?next=${encodeURIComponent(pathname)}`);
      return;
    }
    if (user?.role !== "buyer") {
      setMessage(
        "Buyer account required. Seller and admin accounts cannot purchase.",
      );
      return;
    }
    if (!selected || quantity < 1 || quantity > selected.stock) {
      setMessage("Select an in-stock variant and valid quantity.");
      return;
    }
    setBusy(true);
    try {
      const cart = await request<Cart>(`/cart/items/${selected.id}`, {
        method: "PUT",
        body: JSON.stringify({ quantity }),
      });
      announceCartQuantity(cart.totalQuantity);
      setAdded(true);
      setMessage(`${quantity} ${plural(quantity, "item")} added to cart.`);
    } catch (error) {
      setMessage(errorMessage(error, "Cart update failed."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="purchase-box">
      <fieldset className="variant-list" disabled={busy}>
        <legend>Variant</legend>
        {product.variants.map((variant) => {
          const sellable = isSellableVariant(variant);
          const attributes = Object.entries(variant.attributes)
            .map(([key, value]) => `${key}: ${value}`)
            .join(", ");
          return (
            <label className="variant-row" key={variant.id}>
              <input
                type="radio"
                name="variant"
                value={variant.id}
                checked={variant.id === variantId}
                disabled={!sellable}
                onChange={() => {
                  setVariantId(variant.id);
                  setQuantity(1);
                }}
              />
              <span className="variant-row-name">
                <strong>{variant.name}</strong>
                <small>
                  {variant.sku}
                  {attributes ? ` / ${attributes}` : ""}
                </small>
              </span>
              <span className="variant-row-price">
                <strong>
                  {formatMoney(variant.priceMinor, variant.currency)}
                </strong>
                <small>
                  {sellable ? `${variant.stock} available` : "Sold out"}
                </small>
              </span>
            </label>
          );
        })}
      </fieldset>
      <label>
        <span>Quantity</span>
        <input
          type="number"
          min="1"
          max={selected?.stock ?? 1}
          value={quantity}
          onChange={(event) => setQuantity(Number(event.target.value))}
          disabled={!selected || busy}
        />
      </label>
      <button
        className="button button-primary"
        type="button"
        disabled={!selected || busy}
        onClick={() => void add()}
      >
        {busy
          ? "Updating cart"
          : !selected
            ? "Sold out"
            : status === "authenticated" && user?.role !== "buyer"
              ? "Buyer access required"
              : "Add to cart"}
      </button>
      {message ? (
        <p
          className={
            added
              ? "form-message success-message"
              : "form-message error-message"
          }
          role="status"
        >
          {message}{" "}
          {added ? (
            <Link className="text-link" href="/cart">
              View cart
            </Link>
          ) : null}
        </p>
      ) : null}
    </div>
  );
}
