import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

function formatDateTime(iso) {
  return new Date(iso).toLocaleString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

const triggerLabels = {
  startup: "beim Start",
  manual: "manuell",
  scheduled: "automatisch",
};

// dataStateLabel describes which published state this machine shows. A
// conflict is left to the editing banner, which also offers the resolution.
function dataStateLabel(publish) {
  if (!publish || publish.conflict) return null;
  if (publish.outdated) return "Neuerer Datenstand wird übernommen …";
  if (publish.pending) return "Datenstand: eigene Änderungen, noch nicht veröffentlicht";
  if (!publish.published) return "Datenstand: noch nicht veröffentlicht";
  return `Datenstand: ${formatDateTime(publish.published.publishedAt)} von ${publish.published.user}`;
}

export default function StatusBar() {
  const [status, setStatus] = useState(null);
  const [publish, setPublish] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(null);

  const loadPublishState = useCallback(async () => {
    try {
      const response = await fetch("/api/publish");
      if (response.ok) setPublish(await response.json());
    } catch {
      // The index status below reports an unreachable backend.
    }
  }, []);

  const loadStatus = useCallback(async () => {
    loadPublishState();
    try {
      const response = await fetch("/api/index/status");
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Status konnte nicht geladen werden.");
      setStatus(data);
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }, [loadPublishState]);

  // Also polled periodically so the scheduled background reindex and
  // adoption of newer published states (every 2 minutes on the backend)
  // show up here without the user doing anything.
  useEffect(() => {
    loadStatus();
    const interval = setInterval(loadStatus, 30000);
    return () => clearInterval(interval);
  }, [loadStatus]);

  async function handleReindex() {
    setLoading(true);
    try {
      const response = await fetch("/api/index/run", { method: "POST" });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Neuindexierung fehlgeschlagen.");
      setStatus(data);
      setError(null);
      loadPublishState();
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setLoading(false);
    }
  }

  const dataState = dataStateLabel(publish);

  const hasErrors = (status?.errors ?? 0) > 0;
  const dotColor = error ? "bg-red-500" : hasErrors ? "bg-amber-500" : "bg-emerald-500";

  return (
    <footer className="flex items-center justify-between border-t border-slate-200 bg-white px-8 py-2.5 text-xs text-slate-500">
      <div className="flex items-center gap-2">
        <span className={`h-2 w-2 shrink-0 rounded-full ${dotColor}`} />
        {error ? (
          <span>{error}</span>
        ) : status ? (
          <span
            title={`${status.scanned} gescannt, ${status.indexed} neu indexiert, ${status.unchanged} unveraendert, ${status.skipped} uebersprungen, ${status.errors} Fehler, ${status.deleted} entfernt`}
          >
            Index aktuell <span className="mx-1">•</span> Letzte Aktualisierung:{" "}
            {formatDateTime(status.finishedAt)} ({triggerLabels[status.trigger] ?? status.trigger})
            {hasErrors && <span className="ml-1 font-medium text-amber-600">• {status.errors} Fehler</span>}
          </span>
        ) : (
          <span>Lade Indexierungsstatus …</span>
        )}
      </div>

      <div className="flex items-center gap-4">
        {dataState && <span>{dataState}</span>}
        <button
          type="button"
          onClick={handleReindex}
          disabled={loading}
          className="flex items-center gap-1.5 rounded-md px-2 py-1 font-medium text-slate-600 transition-colors hover:bg-surface hover:text-primary disabled:opacity-50"
        >
          <RefreshCw size={14} strokeWidth={2} className={loading ? "animate-spin" : ""} />
          {loading ? "Indexiert …" : "Neu indexieren"}
        </button>
      </div>
    </footer>
  );
}
