const cartUpdatedEvent = "cart:updated";

type CartUpdatedDetail = { quantity?: number };

/** Tell listeners such as the header cart badge the new cart quantity. */
export function announceCartQuantity(quantity: number) {
  window.dispatchEvent(
    new CustomEvent<CartUpdatedDetail>(cartUpdatedEvent, {
      detail: { quantity },
    }),
  );
}

/** Listen for cart quantity announcements. Returns an unsubscribe function. */
export function subscribeCartQuantity(listener: (quantity: number) => void) {
  const onCartUpdate = (event: Event) => {
    const quantity = (event as CustomEvent<CartUpdatedDetail>).detail?.quantity;
    if (typeof quantity === "number") listener(quantity);
  };
  window.addEventListener(cartUpdatedEvent, onCartUpdate);
  return () => window.removeEventListener(cartUpdatedEvent, onCartUpdate);
}
