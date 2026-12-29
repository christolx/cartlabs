import { ProductGridSkeleton } from "@/components/product-grid-skeleton";

export default function LoadingStore() {
  return (
    <main className="store-page shell" aria-busy="true">
      <span className="sr-only">Loading store</span>
      <div
        className="store-loading-profile skeleton-block"
        aria-hidden="true"
      />
      <section id="store-catalog" className="catalog">
        <ProductGridSkeleton count={4} />
      </section>
    </main>
  );
}
