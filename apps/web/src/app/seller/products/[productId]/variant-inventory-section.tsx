import type { FormEvent } from "react";
import type { components } from "@/lib/api/schema";
import { Money } from "@/components/marketplace-ui";
import { VariantAttributeFields } from "./variant-attribute-fields";

type Variant = components["schemas"]["Variant"];

export function VariantInventorySection({
  variants,
  busy,
  onAdjustInventory,
  onAddVariant,
}: {
  variants: Variant[];
  busy: string;
  onAdjustInventory: (
    event: FormEvent<HTMLFormElement>,
    variantId: string,
  ) => Promise<void>;
  onAddVariant: (event: FormEvent<HTMLFormElement>) => Promise<void>;
}) {
  return (
    <section className="form-panel product-editor-section" id="variants">
      <div className="panel-heading-row">
        <div>
          <h2>Variants and inventory</h2>
          <p>Track price and stock for each sellable option.</p>
        </div>
        <span className="count-badge">{variants.length}</span>
      </div>
      <p className="editor-section-note">
        Existing variants cannot be edited or deleted.
      </p>
      <div className="variant-management-list">
        {variants.map((variant) => (
          <article className="variant-record" key={variant.id}>
            <div className="variant-record-copy">
              <div className="variant-record-title">
                <h3>{variant.name}</h3>
                <span>{variant.sku}</span>
              </div>
              {Object.keys(variant.attributes).length ? (
                <p>
                  {Object.entries(variant.attributes)
                    .map(([key, value]) => `${key}: ${value}`)
                    .join(", ")}
                </p>
              ) : null}
            </div>
            <dl className="variant-record-metrics">
              <div>
                <dt>Stock</dt>
                <dd>{variant.stock}</dd>
              </div>
              <div>
                <dt>Price</dt>
                <dd>
                  <Money value={variant.priceMinor} />
                </dd>
              </div>
            </dl>
            <details className="variant-inventory-control">
              <summary>Adjust inventory</summary>
              <form
                className="stack-form compact-form"
                onSubmit={(event) => void onAdjustInventory(event, variant.id)}
              >
                <label>
                  <span>Change</span>
                  <input
                    name="delta"
                    type="number"
                    required
                    min={-1000000}
                    max={1000000}
                  />
                </label>
                <label>
                  <span>Reason</span>
                  <input name="reason" minLength={2} maxLength={500} required />
                </label>
                <button
                  className="button button-secondary"
                  disabled={Boolean(busy)}
                >
                  Apply adjustment
                </button>
              </form>
            </details>
          </article>
        ))}
      </div>
      <details className="management-disclosure">
        <summary>Add variant</summary>
        <form
          className="stack-form two-column-form compact-form"
          onSubmit={onAddVariant}
        >
          <label>
            <span>SKU</span>
            <input name="sku" required />
          </label>
          <label>
            <span>Variant name</span>
            <input name="name" required />
          </label>
          <label>
            <span>Price (IDR)</span>
            <input name="priceMinor" type="number" min="0" required />
          </label>
          <label>
            <span>Initial stock</span>
            <input name="stock" type="number" min="0" required />
          </label>
          <VariantAttributeFields />
          <button
            className="button button-primary form-wide"
            disabled={Boolean(busy)}
          >
            Add variant
          </button>
        </form>
      </details>
    </section>
  );
}
