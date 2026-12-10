import { lazy, Suspense, useEffect, useState } from "react";
import { Route, Switch, useLocation } from "wouter";
import { setUnauthorizedHandler, token } from "./api/client";
import { ConnectingBanner } from "./components/ConnectingBanner";
import { NoteView } from "./components/NoteView";
import { Home } from "./components/Home";
import { TokenGate } from "./components/TokenGate";

// CodeMirror is the heaviest dependency and is only needed when editing.
const NoteEditor = lazy(() => import("./components/NoteEditor").then((m) => ({ default: m.NoteEditor })));

export default function App() {
  const [authed, setAuthed] = useState(() => !!token.get());

  useEffect(() => {
    setUnauthorizedHandler(() => {
      token.clear();
      setAuthed(false);
    });
  }, []);

  const signOut = () => {
    token.clear();
    setAuthed(false);
  };

  return (
    <>
      <ConnectingBanner />
      {authed ? <Routes onSignOut={signOut} /> : <TokenGate onDone={() => setAuthed(true)} />}
    </>
  );
}

function Routes({ onSignOut }: { onSignOut: () => void }) {
  const [loc, navigate] = useLocation();

  // Cmd/Ctrl+K from a note goes to search. (Home handles it itself.)
  useEffect(() => {
    if (loc === "/") return;
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        navigate("/");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [loc, navigate]);

  return (
    <Switch>
      <Route path="/n/:id/edit">
        {(p) => (
          <Suspense fallback={null}>
            <NoteEditor key={p.id} id={p.id} />
          </Suspense>
        )}
      </Route>
      <Route path="/n/:id">{(p) => <NoteView key={p.id} id={p.id} />}</Route>
      <Route>
        <Home onSignOut={onSignOut} />
      </Route>
    </Switch>
  );
}
