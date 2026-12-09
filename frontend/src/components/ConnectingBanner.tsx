import { useSyncExternalStore } from "react";
import { slowRequests } from "../api/client";

/** Shown when a request is slow, which on the free tier means a cold start. */
export function ConnectingBanner() {
  const slow = useSyncExternalStore(slowRequests.subscribe, slowRequests.isSlow);
  if (!slow) return null;
  return (
    <div className="banner" role="status">
      Connecting to the server. It may be waking up, which can take up to a minute.
    </div>
  );
}
