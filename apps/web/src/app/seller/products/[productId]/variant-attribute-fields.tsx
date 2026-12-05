"use client";

import { useState } from "react";

export function VariantAttributeFields() {
  const [rows, setRows] = useState([{ id: 0, key: "", value: "" }]);
  return (
    <div className="attribute-fields">
      <span>Attributes</span>
      {rows.map((row, index) => (
        <div className="attribute-row" key={row.id}>
          <input
            name="attributeKey"
            aria-label={`Attribute ${index + 1} name`}
            placeholder="Name"
          />
          <input
            name="attributeValue"
            aria-label={`Attribute ${index + 1} value`}
            placeholder="Value"
          />
          {rows.length > 1 ? (
            <button
              className="text-button"
              type="button"
              aria-label={`Remove attribute ${index + 1}`}
              onClick={() =>
                setRows((current) =>
                  current.filter((item) => item.id !== row.id),
                )
              }
            >
              −
            </button>
          ) : null}
        </div>
      ))}
      <button
        className="text-button attribute-add"
        type="button"
        onClick={() =>
          setRows((current) => [
            ...current,
            { id: Date.now(), key: "", value: "" },
          ])
        }
      >
        + Add attribute
      </button>
    </div>
  );
}
