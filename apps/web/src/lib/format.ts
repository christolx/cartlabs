export function formatMoney(value: number, currency: string) {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency,
    maximumFractionDigits: 0,
  }).format(value);
}

export function formatDate(
  value: string,
  precision: "date" | "datetime" = "datetime",
) {
  return new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    ...(precision === "datetime" ? { timeStyle: "short" } : {}),
  }).format(new Date(value));
}

/** Turns API enum values such as `ready_to_ship` into `ready to ship`. */
export function humanize(value: string) {
  return value.replaceAll("_", " ");
}

/** Picks the singular or plural form of a word for a count. */
export function plural(
  count: number,
  singular: string,
  pluralForm = `${singular}s`,
) {
  return count === 1 ? singular : pluralForm;
}
