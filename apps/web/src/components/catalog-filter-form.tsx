"use client";

import { useRouter } from "next/navigation";
import { useTransition, type FormEvent, type ReactNode } from "react";

/**
 * GET filter form that navigates in place: no document reload, no scroll jump,
 * and `aria-busy` while results load. Still submits natively without JS.
 */
export function CatalogFilterForm({
  action,
  children,
}: {
  action: string;
  children: ReactNode;
}) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = new URLSearchParams();
    for (const [name, value] of new FormData(event.currentTarget))
      if (typeof value === "string" && value.trim())
        query.set(name, value.trim());
    startTransition(() =>
      router.push(query.size ? `${action}?${query}` : action, {
        scroll: false,
      }),
    );
  }

  return (
    <form
      className="filters"
      method="get"
      action={action}
      aria-busy={pending}
      onSubmit={applyFilters}
    >
      {children}
    </form>
  );
}
