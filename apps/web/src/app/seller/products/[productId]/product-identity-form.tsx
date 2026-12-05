import type { FormEvent } from "react";
import type { components } from "@/lib/api/schema";

type Product = components["schemas"]["ProductDetail"];
type Category = components["schemas"]["Category"];

export function ProductIdentityForm({
  product,
  categories,
  busy,
  onSubmit,
}: {
  product: Product;
  categories: Category[];
  busy: string;
  onSubmit: (event: FormEvent<HTMLFormElement>) => Promise<void>;
}) {
  return (
    <section className="form-panel product-editor-section" id="identity">
      <h2>Product identity</h2>
      <form className="stack-form" onSubmit={onSubmit}>
        <label>
          <span>Category</span>
          <select
            name="categoryId"
            defaultValue={product.category.id}
            required
            disabled={Boolean(busy)}
          >
            {categories.map((category) => (
              <option key={category.id} value={category.id}>
                {category.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span>Name</span>
          <input
            name="name"
            defaultValue={product.name}
            required
            disabled={Boolean(busy)}
          />
        </label>
        <label>
          <span>Slug</span>
          <input
            name="slug"
            pattern="[a-z0-9]+(?:-[a-z0-9]+)*"
            defaultValue={product.slug}
            required
            disabled={Boolean(busy)}
          />
        </label>
        <label>
          <span>Description</span>
          <textarea
            name="description"
            rows={6}
            defaultValue={product.description}
            required
            disabled={Boolean(busy)}
          />
        </label>
        <button className="button button-primary" disabled={Boolean(busy)}>
          Save product details
        </button>
      </form>
    </section>
  );
}
