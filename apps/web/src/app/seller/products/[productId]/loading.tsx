import { LoadingState } from "@/components/async-state";

export default function LoadingProductEditor() {
  return (
    <main className="workspace-page shell">
      <LoadingState label="Loading product editor" />
    </main>
  );
}
