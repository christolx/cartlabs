import { LoadingState } from "@/components/async-state";

export default function LoadingPurchase() {
  return (
    <main className="workspace-page shell">
      <LoadingState label="Loading purchase" />
    </main>
  );
}
