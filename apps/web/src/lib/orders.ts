import type { components } from "@/lib/api/schema";

type SellerOrderStatus = components["schemas"]["SellerOrderStatus"];

const actionNeededStatuses: readonly SellerOrderStatus[] = [
  "paid",
  "processing",
  "shipped",
];

/** Seller orders still waiting on the seller to move them forward. */
export function needsSellerAction(order: { status: SellerOrderStatus }) {
  return actionNeededStatuses.includes(order.status);
}
