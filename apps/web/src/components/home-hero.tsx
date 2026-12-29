import Image from "next/image";

export function HomeHero() {
  return (
    <section className="home-hero" aria-labelledby="home-title">
      <aside className="hero-kicker" aria-hidden="true">
        <span>Curated goods</span>
        <i />
        <b>01</b>
      </aside>
      <div className="hero-copy">
        <h1 id="home-title">
          Good things.
          <br />
          Still in
          <br />
          stock.
        </h1>
        <p>
          Independent stores.
          <br />
          Verified sellers.
          <br />
          Live inventory.
        </p>
      </div>
      <div className="hero-visual">
        <Image
          src="/images/home-hero-collage-v3.webp"
          alt="Task lamp, woven basket, camera, and waxed jacket"
          fill
          priority
          sizes="55vw"
        />
      </div>
      <aside className="hero-pages" aria-label="Featured collections">
        <span className="active">01</span>
        <span>XX</span>
        <span>XX</span>
      </aside>
    </section>
  );
}
