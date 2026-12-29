import { ProductGridSkeleton } from "@/components/product-grid-skeleton";
import { HomeHero } from "@/components/home-hero";

export default function LoadingHome() {
  return (
    <main className="home-page" aria-busy="true">
      <HomeHero />
      <section id="catalog" className="catalog home-catalog">
        <span className="sr-only">Loading catalog</span>
        <div className="filters" aria-hidden="true">
          <div className="skeleton-control" />
          <div className="skeleton-control" />
          <div className="skeleton-control" />
          <div className="skeleton-control" />
          <div className="skeleton-control" />
        </div>
        <ProductGridSkeleton className="home-product-grid" />
      </section>
    </main>
  );
}
