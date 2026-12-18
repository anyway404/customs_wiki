import { Lock, PencilLine } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

// Polled so a colleague starting or ending an editing session shows up
// without a reload. The lock file itself syncs via OneDrive with a delay of
// seconds to minutes, so polling faster would not make this more current.
const POLL_INTERVAL_MS = 15000;

function formatTime(iso) {
  return new Date(iso).toLocaleString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

async function requestLockStatus(url, method = "GET") {
  const response = await fetch(url, { method });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Bearbeitungsstatus konnte nicht geladen werden.");
  return data;
}

export default function EditLockBanner() {
  const [lock, setLock] = useState(null);
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);

  const runRequest = useCallback(async (url, method) => {
    try {
      setLock(await requestLockStatus(url, method));
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? null : err.message);
    }
  }, []);

  const loadStatus = useCallback(() => runRequest("/api/edit-lock"), [runRequest]);

  useEffect(() => {
    loadStatus();
    const interval = setInterval(loadStatus, POLL_INTERVAL_MS);
    window.addEventListener("focus", loadStatus);
    return () => {
      clearInterval(interval);
      window.removeEventListener("focus", loadStatus);
    };
  }, [loadStatus]);

  async function handleAction(url, method) {
    setBusy(true);
    await runRequest(url, method);
    setBusy(false);
  }

  function handleTakeOver() {
    const { user, machine } = lock.holder;
    const confirmed = window.confirm(
      `Nur im Notfall verwenden.\n\n${user} (PC ${machine}) bearbeitet gerade. ` +
        "Wenn Sie übernehmen, kann diese Person nichts mehr ändern, bis Sie fertig sind. " +
        "Klären Sie das wenn möglich vorher ab.\n\nTrotzdem übernehmen?",
    );
    if (confirmed) handleAction("/api/edit-lock/takeover", "POST");
  }

  if (error) {
    return <div className="border-b border-red-200 bg-red-50 px-8 py-2 text-xs text-red-700">{error}</div>;
  }
  if (!lock?.holder) return null;

  if (lock.mine) {
    return (
      <div className="flex items-center justify-between gap-4 border-b border-sky-200 bg-sky-50 px-8 py-2 text-xs text-sky-800">
        <span className="flex items-center gap-2">
          <PencilLine size={14} strokeWidth={2} />
          Sie bearbeiten gerade. Andere können solange nichts ändern.
        </span>
        <button
          type="button"
          onClick={() => handleAction("/api/edit-lock", "DELETE")}
          disabled={busy}
          className="rounded-md px-2 py-1 font-medium transition-colors hover:bg-sky-100 disabled:opacity-50"
        >
          Bearbeitung beenden
        </button>
      </div>
    );
  }

  return (
    <div className="flex items-center justify-between gap-4 border-b border-amber-200 bg-amber-50 px-8 py-2 text-xs text-amber-800">
      <span className="flex items-center gap-2">
        <Lock size={14} strokeWidth={2} />
        {lock.holder.user} (PC {lock.holder.machine}) bearbeitet gerade seit {formatTime(lock.holder.acquiredAt)}.
        Änderungen sind bis dahin gesperrt, Suchen funktioniert normal.
      </span>
      <button
        type="button"
        onClick={handleTakeOver}
        disabled={busy}
        className="shrink-0 rounded-md px-2 py-1 font-medium transition-colors hover:bg-amber-100 disabled:opacity-50"
      >
        Trotzdem übernehmen
      </button>
    </div>
  );
}
