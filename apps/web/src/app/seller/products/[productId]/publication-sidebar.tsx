import type { components } from "@/lib/api/schema";
import type { ReadinessItem } from "./product-readiness";

type ProductStatus = components["schemas"]["ProductDetail"]["status"];

export function PublicationSidebar({
  status,
  readiness,
  canPublish,
  busy,
  onArchive,
  onPublish,
}: {
  status: ProductStatus;
  readiness: ReadinessItem[];
  canPublish: boolean;
  busy: string;
  onArchive: () => void;
  onPublish: () => void;
}) {
  return (
    <aside className="editor-sidebar" id="publication">
      <section className="editor-readiness-panel">
        <div className="editor-sidebar-heading">
          <div>
            <span>Publication</span>
            <h2>Listing readiness</h2>
          </div>
          <strong>
            {readiness.filter((item) => item.complete).length} /{" "}
            {readiness.length}
          </strong>
        </div>
        <ol className="editor-readiness-list">
          {readiness.map((item) => (
            <li className={item.complete ? "is-complete" : ""} key={item.href}>
              <a href={item.href}>
                <i aria-hidden="true">{item.complete ? "✓" : "!"}</i>
                <span>
                  <strong>{item.label}</strong>
                  <small>{item.detail}</small>
                </span>
              </a>
            </li>
          ))}
        </ol>
        <div className="editor-publication-action">
          {status === "published" ? (
            <>
              <p>
                Archive removes listing from marketplace until you republish it.
              </p>
              <button
                className="button button-secondary"
                type="button"
                disabled={Boolean(busy)}
                onClick={onArchive}
              >
                {busy === "archive" ? "Archiving" : "Archive listing"}
              </button>
            </>
          ) : status === "suspended" ? (
            <p>Admin reinstatement required.</p>
          ) : (
            <>
              <p>
                Publishing is immediate. Product needs active in-stock variant
                and image.
              </p>
              <button
                className="button button-primary"
                type="button"
                disabled={!canPublish || Boolean(busy)}
                onClick={onPublish}
              >
                {busy === "publish"
                  ? "Publishing"
                  : status === "archived"
                    ? "Republish"
                    : "Publish"}
              </button>
              {!canPublish ? (
                <p className="helper-text">
                  Complete missing items above to enable publishing.
                </p>
              ) : null}
            </>
          )}
        </div>
      </section>
    </aside>
  );
}
