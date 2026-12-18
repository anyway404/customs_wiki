import { DatabaseBackup, FolderOpen, Info } from "lucide-react";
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

function formatSize(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export default function Settings() {
  const [data, setData] = useState(null);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState(null);
  const [message, setMessage] = useState(null);

  const loadBackups = useCallback(async () => {
    try {
      const response = await fetch("/api/backups");
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || "Backups konnten nicht geladen werden.");
      setData(body);
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadBackups();
  }, [loadBackups]);

  async function handleCreate() {
    setCreating(true);
    setMessage(null);
    try {
      const response = await fetch("/api/backups", { method: "POST" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || "Backup konnte nicht erstellt werden.");
      setData(body);
      setError(null);
      if (body.created) setMessage(`Backup erstellt: ${body.created.name} (${formatSize(body.created.size)})`);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setCreating(false);
    }
  }

  async function handleOpenFolder() {
    try {
      const response = await fetch("/api/backups/open-folder", { method: "POST" });
      if (!response.ok) {
        const body = await response.json();
        throw new Error(body.error || "Ordner konnte nicht geöffnet werden.");
      }
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }

  const backups = data?.backups ?? [];
  const totalSize = backups.reduce((sum, entry) => sum + entry.size, 0);

  return (
    <div className="flex flex-col gap-6 p-8">
      <div>
        <h1 className="text-xl font-semibold text-primary">Einstellungen</h1>
        <p className="mt-1 text-sm text-slate-500">Datensicherung der Kundendaten, Tags und Wissensdatenbank</p>
      </div>

      <section className="flex max-w-3xl flex-col gap-4 rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="flex items-center gap-2 text-base font-semibold text-primary">
              <DatabaseBackup size={18} strokeWidth={2} />
              Backup
            </h2>
            <p className="mt-1 text-sm text-slate-500">
              Wird automatisch einmal täglich erstellt. Die letzten {data?.keep ?? 10} Backups werden aufbewahrt.
            </p>
          </div>
          <div className="flex shrink-0 gap-2">
            <button
              type="button"
              onClick={handleOpenFolder}
              className="flex items-center gap-1.5 rounded-lg border border-slate-200 px-3 py-2 text-sm font-medium text-slate-600 transition-colors hover:bg-surface hover:text-primary"
            >
              <FolderOpen size={16} strokeWidth={2} />
              Ordner öffnen
            </button>
            <button
              type="button"
              onClick={handleCreate}
              disabled={creating}
              className="flex items-center gap-1.5 rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-primary-light disabled:opacity-50"
            >
              <DatabaseBackup size={16} strokeWidth={2} />
              {creating ? "Sichert …" : "Jetzt sichern"}
            </button>
          </div>
        </div>

        {error && <div className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{error}</div>}
        {message && <div className="rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700">{message}</div>}

        {data && (
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
            <dt className="text-slate-500">Backup-Ordner</dt>
            <dd className="break-all font-mono text-xs leading-5 text-slate-700">{data.folder}</dd>
            <dt className="text-slate-500">Datenbank</dt>
            <dd className="break-all font-mono text-xs leading-5 text-slate-700">{data.database}</dd>
            <dt className="text-slate-500">Speicherbedarf</dt>
            <dd className="text-slate-700">
              {formatSize(totalSize)} ({backups.length} {backups.length === 1 ? "Backup" : "Backups"})
            </dd>
          </dl>
        )}

        <div className="flex flex-col divide-y divide-slate-100 rounded-lg border border-slate-200">
          {backups.map((entry, i) => (
            <div key={entry.name} className="flex items-center justify-between px-4 py-2.5 text-sm">
              <span className="text-slate-700">
                {formatDateTime(entry.createdAt)}
                {i === 0 && (
                  <span className="ml-2 rounded-full bg-emerald-50 px-2 py-0.5 text-xs font-medium text-emerald-700">
                    neuestes
                  </span>
                )}
              </span>
              <span className="text-slate-500">{formatSize(entry.size)}</span>
            </div>
          ))}
          {!loading && backups.length === 0 && (
            <p className="px-4 py-6 text-center text-sm text-slate-400">Noch keine Backups vorhanden.</p>
          )}
        </div>

        <div className="flex gap-3 rounded-lg bg-surface px-4 py-3 text-sm text-slate-600">
          <Info size={16} strokeWidth={2} className="mt-0.5 shrink-0 text-slate-400" />
          <div className="flex flex-col gap-1.5">
            <p>
              Das Backup enthält Kundenstammdaten, Tags, Beschreibungen und Wiki-Artikel. Die Dokumente selbst liegen
              als normale Dateien im Dokumentenordner, das Backup liegt im selben Ordner. Wird dieser Ordner mit
              OneDrive/SharePoint synchronisiert, ist beides zusammen gesichert.
            </p>
            <p>
              <span className="font-medium">Wiederherstellen:</span> App schliessen, die Datei{" "}
              <span className="font-mono text-xs">customswiki.db</span> aus dem gewünschten Backup-ZIP in den oben
              angezeigten Datenbank-Ordner entpacken (bestehende Datei ersetzen), dort die Dateien{" "}
              <span className="font-mono text-xs">customswiki.db-wal</span> und{" "}
              <span className="font-mono text-xs">customswiki.db-shm</span> löschen, falls vorhanden, und die App
              neu starten.
            </p>
          </div>
        </div>
      </section>
    </div>
  );
}
