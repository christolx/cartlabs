import Link from "next/link";

export function SiteFooter() {
  return (
    <footer className="site-footer">
      <div className="footer-main">
        <div className="footer-brand">
          <strong>Cartlabs</strong>
          <p>
            Independent stores.
            <br />
            Verified sellers.
            <br />
            Live inventory.
          </p>
        </div>
        <nav aria-label="Footer">
          <Link href="/#catalog">Browse catalog</Link>
          <Link href="/about">About</Link>
          <Link href="/docs">Docs</Link>
        </nav>
        <p className="footer-region">Indonesia (IDR)</p>
        <nav className="footer-social" aria-label="Social links">
          <a
            href="https://christofletjhai.dev"
            target="_blank"
            rel="noopener noreferrer"
          >
            christofletjhai.dev
          </a>
        </nav>
      </div>
      <div className="footer-legal">
        <span>© 2026 Cartlabs</span>
        <span>All rights reserved.</span>
        <i aria-hidden="true" />
      </div>
    </footer>
  );
}
