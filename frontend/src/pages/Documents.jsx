import { AlertTriangle, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import UploadDialog from "../components/documents/UploadDialog";
import SearchResultCard from "../components/search/SearchResultCard";

const typeFilters = [
  { value: "pdf", label: "PDF" },
  { value: "word", label: "Word" },
  { value: "excel", label: "Excel" },
  { value: "email", label: "E-Mail" },
];

function formatDateTime(iso) {
  return new Date(iso).toLocaleString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default function Documents() {
  const [documents, setDocuments] = useState([]);
  const [loading, setLoading] = useState(true);
  const [reindexing, setReindexing] = useState(false);
  const [loadError, setLoadError] = useState(null);
  const [selectedType, setSelectedType] = useState("all");
  const [actionMessage, setActionMessage] = useState(null);
  const [lastLoad, setLastLoad] = useState(null);
  const [customers, setCustomers] = useState([]);
  const [root, setRoot] = useState(null);

  useEffect(() => {
    fetch("/api/health")
      .then((response) => response.json())
      .then((data) => setRoot(data.root ?? null))
      .catch(() => {});
  }, []);

  const loadCustomers = useCallback(() => {
    fetch("/api/customers")
      .then((response) => response.json())
      .then((data) => setCustomers(data.customers ?? []))
      .catch(() => {});
  }, []);

  const loadDocuments = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const response = await fetch("/api/search");
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokumente konnten nicht geladen werden.");
      setDocuments(data.results ?? []);
      setLastLoad(new Date());
    } catch (error) {
      setLoadError(
        error instanceof TypeError
          ? "Backend nicht erreichbar. Läuft der Go-Server auf Port 8090?"
          : error.message,
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCustomers();
    loadDocuments();
  }, [loadCustomers, loadDocuments]);

  // "Ordner neu einlesen" re-scans the synced folder for new/changed/
  // deleted files (same as the status bar's manual reindex) and then
  // refreshes this list from the resulting search index.
  async function handleReindexAndReload() {
    setReindexing(true);
    try {
      await fetch("/api/index/run", { method: "POST" });
    } catch {
      // loadDocuments below will surface a "backend unreachable" error if this failed
    }
    await loadDocuments();
    setReindexing(false);
  }

  const customerByFolderName = new Map(customers.map((customer) => [customer.folderName, customer]));
  function customerLink(folderName) {
    return customerByFolderName.get(folderName)?.id;
  }

  const filteredDocuments = useMemo(() => {
    if (selectedType === "all") return documents;
    return documents.filter((document) => document.type === selectedType);
  }, [documents, selectedType]);

  async function handleOpen(document) {
    setActionMessage(null);
    try {
      const response = await fetch("/api/documents/open", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ path: document.path }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokument konnte nicht geöffnet werden.");
      setActionMessage({ type: "success", text: `„${document.name}“ wird geöffnet …` });
    } catch (error) {
      setActionMessage({ type: "error", text: error.message });
    }
    setTimeout(() => setActionMessage(null), 5000);
  }

  function handleChanged() {
    loadDocuments();
    loadCustomers();
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-primary">Dokumentenarchiv</h1>
          {root && <p className="mt-1 text-sm text-slate-500">Dokumentenordner: {root}</p>}
        </div>
        <button
          type="button"
          onClick={handleReindexAndReload}
          disabled={reindexing}
          className="flex shrink-0 items-center gap-1.5 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light disabled:opacity-60"
        >
          <RefreshCw size={16} strokeWidth={2} className={reindexing ? "animate-spin" : ""} />
          Ordner neu einlesen
        </button>
      </div>

      {loadError && (
        <div className="flex items-center gap-2 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">
          <AlertTriangle size={16} strokeWidth={1.8} />
          {loadError}
        </div>
      )}

      {actionMessage && (
        <div
          className={`rounded-lg px-4 py-3 text-sm ${
            actionMessage.type === "error" ? "bg-red-50 text-red-700" : "bg-emerald-50 text-emerald-700"
          }`}
        >
          {actionMessage.text}
        </div>
      )}

      {!loadError && (
        <>
          <UploadDialog customers={customers} onUploaded={handleChanged} />

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setSelectedType("all")}
              className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
                selectedType === "all" ? "bg-primary text-white" : "bg-white text-slate-600 hover:bg-surface"
              }`}
            >
              Alle ({documents.length})
            </button>
            {typeFilters.map((filter) => (
              <button
                key={filter.value}
                type="button"
                onClick={() => setSelectedType(filter.value)}
                className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
                  selectedType === filter.value
                    ? "bg-primary text-white"
                    : "bg-white text-slate-600 hover:bg-surface"
                }`}
              >
                {filter.label}
              </button>
            ))}
          </div>

          <div className="flex flex-col gap-3">
            {filteredDocuments.map((document) => (
              <SearchResultCard
                key={document.path}
                document={document}
                customerId={customerLink(document.customer)}
                customerName={document.customer}
                onOpen={handleOpen}
                onChanged={handleChanged}
              />
            ))}
            {!loading && filteredDocuments.length === 0 && (
              <p className="py-8 text-center text-sm text-slate-400">Keine Dokumente gefunden.</p>
            )}
          </div>

          {lastLoad && (
            <p className="text-xs text-slate-400">Zuletzt geladen: {formatDateTime(lastLoad.toISOString())}</p>
          )}
        </>
      )}
    </div>
  );
}
