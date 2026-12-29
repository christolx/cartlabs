"use client";

import Link from "next/link";
import { useCallback } from "react";
import type { components } from "@/lib/api/schema";
import { RequireRoles } from "@/components/require-role";
import { useSession } from "@/components/session-provider";
import { EmptyState, ErrorState, LoadingState } from "@/components/async-state";
import { PageHeading } from "@/components/marketplace-ui";
import { useResource } from "@/lib/use-resource";
import { formatDate, humanize, plural } from "@/lib/format";

type Notification = components["schemas"]["Notification"];

function NotificationsContent() {
  const { request, user } = useSession();
  const fetchItems = useCallback(
    async () =>
      (await request<{ items: Notification[] }>("/notifications")).items,
    [request],
  );
  const {
    data: items,
    error,
    reload: load,
  } = useResource(
    fetchItems,
    "Notifications unavailable.",
    undefined,
    "notifications",
  );
  if (error)
    return (
      <ErrorState
        title="Notifications unavailable"
        message={error}
        retry={() => void load()}
      />
    );
  if (!items) return <LoadingState label="Loading notifications" />;
  return (
    <>
      <PageHeading
        title="Notifications"
        description="Durable events for current account, newest first."
        family="ACCOUNT / EVENTS"
        index="01"
        meta={
          <span>
            {items.length} {plural(items.length, "event")}
          </span>
        }
      />
      {!items.length ? (
        <EmptyState
          title="No notifications"
          message="Marketplace events for your account appear here."
        />
      ) : (
        <div className="notification-feed">
          <h2 className="notification-day">
            Newest first / {items.length} {plural(items.length, "event")}
          </h2>
          {items.map((item) => (
            <article className={item.readAt ? "" : "is-unread"} key={item.id}>
              <div className="notification-meta">
                <span>{humanize(item.kind)}</span>
                <time dateTime={item.createdAt}>
                  {formatDate(item.createdAt)}
                </time>
              </div>
              <div className="notification-content">
                <h2>{item.title}</h2>
                <p>{item.body}</p>
                {item.href ? (
                  <Link className="notification-link" href={item.href}>
                    {user?.role === "seller"
                      ? "View seller orders"
                      : "View purchase"}
                  </Link>
                ) : null}
              </div>
              <span className="notification-read-state">
                {item.readAt ? "Read" : "New"}
              </span>
            </article>
          ))}
        </div>
      )}
    </>
  );
}

export default function NotificationsPage() {
  return (
    <main className="workspace-page shell">
      <RequireRoles roles={["buyer", "seller"]}>
        <NotificationsContent />
      </RequireRoles>
    </main>
  );
}
