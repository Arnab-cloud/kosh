import { lazy, Suspense, useEffect, useState } from "react";
import { Route, Switch } from "wouter";
import { setUnauthorizedHandler, token } from "./api/client";
import { ConnectingBanner } from "./components/ConnectingBanner";
import { NoteView } from "./components/NoteView";
import { Sidebar } from "./components/Sidebar";
import { useActiveNoteId } from "./lib/route";
import { TokenGate } from "./components/TokenGate";
import { NotesProvider, useNotes } from "./notes/NotesContext";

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
      {authed ? (
        <NotesProvider>
          <Shell onSignOut={signOut} />
        </NotesProvider>
      ) : (
        <TokenGate onDone={() => setAuthed(true)} />
      )}
    </>
  );
}

function Shell({ onSignOut }: { onSignOut: () => void }) {
  const onNote = useActiveNoteId() !== null;
  return (
    // On narrow screens only one of list / note is visible at a time.
    <div className={"shell" + (onNote ? " has-note" : "")}>
      <Sidebar onSignOut={onSignOut} />
      <main className="main">
        <Switch>
          <Route path="/n/:id/edit">{(p) => <Suspense fallback={null}><NoteEditor key={p.id} id={p.id} /></Suspense>}</Route>
          <Route path="/n/:id">{(p) => <NoteView key={p.id} id={p.id} />}</Route>
          <Route><Welcome /></Route>
        </Switch>
      </main>
    </div>
  );
}

function Welcome() {
  const { status, total, q } = useNotes();
  useEffect(() => {
    document.title = "Kosh";
  }, []);
  const none = status === "ready" && total === 0 && !q;
  return (
    <div className="welcome">
      <p>{none ? "Your first note starts with “New note”." : "Pick a note, or search with Ctrl K."}</p>
    </div>
  );
}
