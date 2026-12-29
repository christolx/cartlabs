"use client";

import Image from "next/image";
import { useState } from "react";
import type { components } from "@/lib/api/schema";
import { plural } from "@/lib/format";

type ProductImage = components["schemas"]["ProductDetail"]["images"][number];

export function ProductGallery({ images }: { images: ProductImage[] }) {
  const [selected, setSelected] = useState(0);
  const image = images[selected];

  return (
    <div className="detail-gallery">
      <div className="detail-media">
        <span className="detail-media-index" aria-hidden="true">
          {String(selected + 1).padStart(2, "0")}
        </span>
        {image ? (
          <Image
            key={image.id}
            src={image.url}
            alt={image.altText}
            fill
            priority={selected === 0}
            sizes="(max-width: 1023px) 100vw, 58vw"
          />
        ) : (
          <div className="image-fallback">Image pending</div>
        )}
        <span className="media-count">
          {images.length} {plural(images.length, "image")}
        </span>
      </div>
      {images.length > 1 ? (
        <div
          className="detail-thumbnail-rail"
          role="group"
          aria-label="Product images"
        >
          {images.map((item, index) => (
            <button
              className="detail-thumbnail"
              type="button"
              key={item.id}
              aria-label={`Show image ${index + 1} of ${images.length}`}
              aria-pressed={index === selected}
              onClick={() => setSelected(index)}
            >
              <Image src={item.url} alt="" width={96} height={72} />
              <span aria-hidden="true">
                {String(index + 1).padStart(2, "0")}
              </span>
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
