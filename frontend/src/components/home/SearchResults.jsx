import SearchResultCard from "../search/SearchResultCard";

const typeFilters = [
  { value: "pdf", label: "PDF" },
  { value: "word", label: "Word" },
  { value: "excel", label: "Excel" },
  { value: "email", label: "E-Mail" },
];

export default function SearchResults({
  documents,
  loading,
  error,
  customerLink,
  selectedTypes,
  onSelectAllTypes,
  onSelectType,
  openMessage,
  onOpenDocument,
  onChanged,
}) {
  return (
    <section id="suchergebnisse" className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold text-slate-800">Suchergebnisse</h2>
        <span className="text-sm text-slate-400">{documents.length} Ergebnisse</span>
      </div>

      <div className="mt-4 flex flex-wrap gap-2">
        <button
          type="button"
          onClick={onSelectAllTypes}
          className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
            selectedTypes.size === 0
              ? "bg-primary text-white"
              : "bg-surface text-slate-600 hover:bg-slate-200"
          }`}
        >
          Alle
        </button>
        {typeFilters.map((filter) => (
          <button
            key={filter.value}
            type="button"
            onClick={() => onSelectType(filter.value)}
            className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
              selectedTypes.has(filter.value)
                ? "bg-primary text-white"
                : "bg-surface text-slate-600 hover:bg-slate-200"
            }`}
          >
            {filter.label}
          </button>
        ))}
      </div>

      {error && (
        <div className="mt-4 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">{error}</div>
      )}

      {openMessage && (
        <div
          className={`mt-4 rounded-lg px-3 py-2 text-xs ${
            openMessage.type === "error" ? "bg-red-50 text-red-700" : "bg-amber-50 text-amber-700"
          }`}
        >
          {openMessage.text}
        </div>
      )}

      <div className="mt-4 flex flex-col gap-3">
        {loading && <p className="py-8 text-center text-sm text-slate-400">Suche läuft …</p>}
        {!loading && !error && documents.length === 0 && (
          <p className="py-8 text-center text-sm text-slate-400">
            Keine Dokumente gefunden. Passe Suche oder Filter an.
          </p>
        )}
        {!loading &&
          documents.map((document) => (
            <SearchResultCard
              key={document.path}
              document={document}
              customerId={customerLink(document.customer)}
              customerName={document.customer}
              onOpen={onOpenDocument}
              onChanged={onChanged}
            />
          ))}
      </div>
    </section>
  );
}
