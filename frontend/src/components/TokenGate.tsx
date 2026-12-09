import { useState, type FormEvent } from "react";
import { ApiError, checkToken, token } from "../api/client";

export function TokenGate({ onDone }: { onDone: () => void }) {
  const [value, setValue] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const t = value.trim();
    if (!t) return;
    setBusy(true);
    setError("");
    try {
      await checkToken(t);
      token.set(t);
      onDone();
    } catch (err) {
      setError(err instanceof ApiError && err.status === 401 ? "That token wasn't accepted." : (err as Error).message);
      setBusy(false);
    }
  }

  return (
    <main className="gate">
      <form onSubmit={submit}>
        <h1>Kosh</h1>
        <p className="muted">Enter your API token to continue. It's stored in this browser only.</p>
        <label className="sr-only" htmlFor="token">API token</label>
        <input id="token" type="password" autoFocus autoComplete="off" placeholder="API token" value={value} onChange={(e) => setValue(e.target.value)} />
        {error && <p className="error" role="alert">{error}</p>}
        <button className="btn primary" disabled={busy || !value.trim()}>{busy ? "Checking…" : "Continue"}</button>
      </form>
    </main>
  );
}
