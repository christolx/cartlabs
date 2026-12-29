import { connection } from "next/server";
import type { components } from "./schema";

export type ProductPage = components["schemas"]["ProductPage"];
export type ProductDetail = components["schemas"]["ProductDetail"];
export type Category = components["schemas"]["Category"];

export class APIError extends Error {
  constructor(
    public readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

function baseURL() {
  return (
    process.env.API_INTERNAL_URL ??
    process.env.NEXT_PUBLIC_API_URL ??
    "http://localhost:8080/api/v1"
  ).replace(/\/$/, "");
}

/**
 * Reads public API data on the server. Responses are fetched fresh unless
 * `revalidate` (seconds) opts slow-changing data into the shared cache.
 */
export async function apiGet<T>(
  path: string,
  { revalidate }: { revalidate?: number } = {},
): Promise<T> {
  await connection();
  const response = await fetch(`${baseURL()}${path}`, {
    headers: { Accept: "application/json" },
    ...(revalidate ? { next: { revalidate } } : { cache: "no-store" as const }),
  });
  if (!response.ok) {
    let message = `API request failed with status ${response.status}`;
    try {
      const problem = (await response.json()) as { detail?: string };
      if (problem.detail) message = problem.detail;
    } catch {}
    throw new APIError(response.status, message);
  }
  return (await response.json()) as T;
}

/** Categories change rarely, so filters never wait on a fresh round trip. */
export async function getCategories(): Promise<Category[]> {
  const { items } = await apiGet<{ items: Category[] }>("/categories", {
    revalidate: 300,
  });
  return items;
}
