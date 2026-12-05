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
