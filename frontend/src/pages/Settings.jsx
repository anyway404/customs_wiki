import { DatabaseBackup, HardDrive, History } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

function formatDateTime(iso) {
  return new Date(iso).toLocaleString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

async function requestJSON(url, options) {
  const response = await fetch(url, options);
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Anfrage fehlgeschlagen.");
  return data;
}

function Section({ icon: Icon, title, description, children }) {
  return (
    <section className="flex max-w-3xl flex-col gap-4 rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
      <div>
        <h2 className="flex items-center gap-2 text-base font-semibold text-primary">
          <Icon size={18} strokeWidth={2} />
          {title}
        </h2>
        {description && <p className="mt-1 text-sm text-slate-500">{description}</p>}
      </div>
      {children}
    </section>
  );
}

function PathRow({ label, value }) {
  return (
    <>
      <dt className="text-slate-500">{label}</dt>
      <dd className="break-all font-mono text-xs leading-5 text-slate-700">{value}</dd>
    </>
  );
}

function StorageSection({ health, publish }) {
  const published = publish?.published;
  return (
    <Section icon={HardDrive} title="Speicherorte und Datenstand">
      {health && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
          <PathRow label="Dokumentenordner" value={health.root} />
          <PathRow label="Gemeinsame Datenbank" value={health.sharedDatabase} />
          <PathRow label="Lokale Arbeitskopie" value={health.db} />
          <dt className="text-slate-500">Datenstand</dt>
          <dd className="text-slate-700">
            {published
              ? `veröffentlicht am ${formatDateTime(published.publishedAt)} von ${published.user} (PC ${published.machine})`
              : "noch nicht veröffentlicht"}
          </dd>
          <dt className="text-slate-500">Programmversion</dt>
          <dd className="text-slate-700">{health.version}</dd>
        </dl>
      )}
    </Section>
  );
}

function RestoreSection({ onRestored }) {
  const fileInput = useRef(null);
  const [file, setFile] = useState(null);
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState(null);
  const [message, setMessage] = useState(null);

  async function handleRestore() {
    const confirmed = window.confirm(
      `Der Stand aus „${file.name}“ wird wiederhergestellt und für alle veröffentlicht. ` +
        "Alle Änderungen seit diesem Stand gehen verloren.\n\nFortfahren?",
    );
    if (!confirmed) return;

    setRestoring(true);
    setError(null);
    setMessage(null);
    try {
      const body = new FormData();
      body.append("file", file);
      await requestJSON("/api/publish/restore", { method: "POST", body });
      setMessage("Der ältere Stand wurde wiederhergestellt und für alle veröffentlicht.");
      setFile(null);
      fileInput.current.value = "";
      onRestored();
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setRestoring(false);
    }
  }

  return (
    <Section
      icon={History}
      title="Älteren Stand wiederherstellen"
      description="Zum Beispiel nach versehentlich gelöschten Kunden, Tags oder Wiki-Artikeln."
    >
      <ol className="flex list-decimal flex-col gap-1.5 pl-5 text-sm text-slate-600">
        <li>
          OneDrive bzw. SharePoint im Browser öffnen, in den Ordner{" "}
          <span className="font-mono text-xs">_CustomsWiki</span> wechseln.
        </li>
        <li>
          Bei <span className="font-mono text-xs">customswiki.db</span> den <span className="font-medium">Versionsverlauf</span>{" "}
          öffnen und die gewünschte Version <span className="font-medium">herunterladen</span> (nicht „Wiederherstellen“).
        </li>
        <li>Die heruntergeladene Datei hier auswählen und wiederherstellen.</li>
      </ol>

      <div className="flex items-center gap-3">
        <input
          ref={fileInput}
          type="file"
          accept=".db"
          onChange={(event) => setFile(event.target.files[0] ?? null)}
          className="text-sm text-slate-600 file:mr-3 file:rounded-lg file:border file:border-slate-200 file:bg-white file:px-3 file:py-2 file:text-sm file:font-medium file:text-slate-600 hover:file:bg-surface"
        />
        <button
          type="button"
          onClick={handleRestore}
          disabled={!file || restoring}
          className="flex shrink-0 items-center gap-1.5 rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-primary-light disabled:opacity-50"
        >
          <History size={16} strokeWidth={2} />
          {restoring ? "Stellt wieder her …" : "Wiederherstellen"}
        </button>
      </div>

      {error && <div className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{error}</div>}
      {message && <div className="rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-700">{message}</div>}
    </Section>
  );
}

export default function Settings() {
  const [health, setHealth] = useState(null);
  const [publish, setPublish] = useState(null);
  const [error, setError] = useState(null);

  const loadStatus = useCallback(async () => {
    try {
      const [healthStatus, publishStatus] = await Promise.all([requestJSON("/api/health"), requestJSON("/api/publish")]);
      setHealth(healthStatus);
      setPublish(publishStatus);
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }, []);

  useEffect(() => {
    loadStatus();
  }, [loadStatus]);

  return (
    <div className="flex flex-col gap-6 p-8">
      <div>
        <h1 className="text-xl font-semibold text-primary">Einstellungen</h1>
        <p className="mt-1 text-sm text-slate-500">Speicherorte, Datensicherung und Wiederherstellung</p>
      </div>

      {error && <div className="max-w-3xl rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{error}</div>}

      <StorageSection health={health} publish={publish} />

      <Section icon={DatabaseBackup} title="Datensicherung">
        <p className="text-sm text-slate-600">
          Kundenstammdaten, Tags, Beschreibungen und Wiki-Artikel liegen in der gemeinsamen Datenbank auf OneDrive, die
          Dokumente als normale Dateien im Dokumentenordner. OneDrive bzw. SharePoint bewahrt von jeder Datei frühere
          Versionen auf und gelöschte Dateien im Papierkorb. Eine eigene Sicherung ist deshalb nicht nötig.
        </p>
      </Section>

      <RestoreSection onRestored={loadStatus} />
    </div>
  );
}
