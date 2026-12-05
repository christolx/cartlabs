"use client";

import { useCallback, useState, type FormEvent } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import type { components } from "@/lib/api/schema";
import { RequireRole } from "@/components/require-role";
import { useSession } from "@/components/session-provider";
import { ErrorState, LoadingState } from "@/components/async-state";
import { Status } from "@/components/marketplace-ui";
import { ProductImageManager } from "@/components/product-image-manager";
import { errorMessage } from "@/lib/api/browser";
import { useResource } from "@/lib/use-resource";
import { formatDate } from "@/lib/format";
import { ProductIdentityForm } from "./product-identity-form";
import { productReadiness } from "./product-readiness";
import { PublicationSidebar } from "./publication-sidebar";
import { VariantInventorySection } from "./variant-inventory-section";

type Product = components["schemas"]["ProductDetail"];
type Category = components["schemas"]["Category"];

function ProductManagementContent() {
  const { productId } = useParams<{ productId: string }>();
  const { request } = useSession();
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState("");
  const fetchEditor = useCallback(async () => {
    const [nextProduct, categoryResponse] = await Promise.all([
      request<Product>(`/seller/products/${encodeURIComponent(productId)}`),
      request<{ items: Category[] }>("/categories"),
    ]);
    return { product: nextProduct, categories: categoryResponse.items };
  }, [productId, request]);
  const {
    data,
    error,
    reload: load,
  } = useResource(
    fetchEditor,
    "Product unavailable or not owned by this seller.",
  );
  const product = data?.product ?? null;
  const categories = data?.categories ?? [];

  async function run(
    label: string,
    path: string,
    init: RequestInit,
    successMessage: string,
  ) {
    setBusy(label);
    setMessage("");
    try {
      await request(path, init);
      await load();
      setMessage(successMessage);
    } catch (cause) {
      setMessage(errorMessage(cause, "Action failed."));
    } finally {
      setBusy("");
    }
  }

  async function updateProduct(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    await run(
      "product",
      `/seller/products/${productId}`,
      {
        method: "PATCH",
        body: JSON.stringify({
          categoryId: data.get("categoryId"),
          name: data.get("name"),
          slug: data.get("slug"),
          description: data.get("description"),
        }),
      },
      "Product details saved.",
    );
  }
  async function addVariant(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const attributeKeys = data.getAll("attributeKey").map(String);
    const attributeValues = data.getAll("attributeValue").map(String);
    const attributes = Object.fromEntries(
      attributeKeys
        .map((key, index) => [
          key.trim(),
          (attributeValues[index] ?? "").trim(),
        ])
        .filter(([key, value]) => Boolean(key && value)),
    );
    await run(
      "variant",
      `/seller/products/${productId}/variants`,
      {
        method: "POST",
        body: JSON.stringify({
          sku: data.get("sku"),
          name: data.get("name"),
          attributes,
          priceMinor: Number(data.get("priceMinor")),
          currency: "IDR",
          stock: Number(data.get("stock")),
        }),
      },
      "Variant added.",
    );
    form.reset();
  }
  async function adjustInventory(
    event: FormEvent<HTMLFormElement>,
    variantId: string,
  ) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    await run(
      variantId,
      `/seller/variants/${variantId}/inventory`,
      {
        method: "PATCH",
        body: JSON.stringify({
          delta: Number(data.get("delta")),
          reason: data.get("reason"),
        }),
      },
      "Inventory adjusted.",
    );
    form.reset();
  }

  if (error)
    return (
      <ErrorState
        title="Product unavailable"
        message={error}
        retry={() => void load()}
      />
    );
  if (!product) return <LoadingState label="Loading product" />;
  const { canPublish, items: readiness } = productReadiness(product);
  return (
    <>
      <header className="product-editor-header">
        <div className="product-editor-context">
          <Link href="/seller/products">← Back to products</Link>
          <span>Product editor</span>
        </div>
        <div className="product-editor-heading">
          <div>
            <h1>{product.name}</h1>
            <p>Updated {formatDate(product.updatedAt, "date")}</p>
          </div>
          <Status value={product.status} />
        </div>
      </header>
      {product.status === "suspended" ? (
        <div className="notice notice-danger">
          <strong>Listing suspended</strong>
          <p>
            You may update content and inventory, but only admin can reinstate
            publication.
          </p>
        </div>
      ) : null}
      {message ? (
        <p className="action-message" role="status">
          {message}
        </p>
      ) : null}
      <div className="product-editor-layout">
        <div className="product-editor-main">
          <ProductIdentityForm
            product={product}
            categories={categories}
            busy={busy}
            onSubmit={updateProduct}
          />
          <VariantInventorySection
            variants={product.variants}
            busy={busy}
            onAdjustInventory={adjustInventory}
            onAddVariant={addVariant}
          />
          <div id="media" className="editor-media-section">
            <ProductImageManager
              productId={productId}
              status={product.status}
              images={product.images}
              onChanged={load}
            />
          </div>
        </div>
        <PublicationSidebar
          status={product.status}
          readiness={readiness}
          canPublish={canPublish}
          busy={busy}
          onArchive={() =>
            void run(
              "archive",
              `/seller/products/${productId}/archive`,
              {
                method: "POST",
              },
              "Listing archived.",
            )
          }
          onPublish={() =>
            void run(
              "publish",
              `/seller/products/${productId}/publish`,
              {
                method: "POST",
              },
              product.status === "archived"
                ? "Listing republished."
                : "Listing published.",
            )
          }
        />
      </div>
    </>
  );
}

export default function SellerProductPage() {
  return (
    <main className="workspace-page shell">
      <RequireRole role="seller">
        <ProductManagementContent />
      </RequireRole>
    </main>
  );
}
