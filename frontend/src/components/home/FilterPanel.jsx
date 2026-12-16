import { Calendar } from "lucide-react";

const typeOptions = [
  { value: "pdf", label: "PDF" },
  { value: "word", label: "Word" },
  { value: "excel", label: "Excel" },
  { value: "email", label: "E-Mail" },
];

export default function FilterPanel({
  customers,
  selectedCustomer,
  onSelectCustomer,
  selectedTypes,
  onToggleType,
  tags,
  selectedTags,
  onToggleTag,
  onReset,
}) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold text-slate-800">Filter</h2>
        <button type="button" onClick={onReset} className="text-sm font-medium text-secondary hover:underline">
          Zurücksetzen
        </button>
      </div>

      <div className="mt-4">
        <label className="text-xs font-medium text-slate-500">Kunde</label>
        <select
          value={selectedCustomer}
          onChange={(event) => onSelectCustomer(event.target.value)}
          className="mt-1.5 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
        >
          <option value="all">Alle Kunden</option>
          {customers.map((customer) => (
            <option key={customer.folderName} value={customer.folderName}>
              {customer.name}
            </option>
          ))}
        </select>
      </div>

      <div className="mt-4">
        <p className="text-xs font-medium text-slate-500">Dokumenttyp</p>
        <div className="mt-1.5 grid grid-cols-2 gap-2">
          {typeOptions.map((option) => (
            <label key={option.value} className="flex items-center gap-2 text-sm text-slate-600">
              <input
                type="checkbox"
                checked={selectedTypes.has(option.value)}
                onChange={() => onToggleType(option.value)}
                className="h-4 w-4 rounded border-slate-300 text-primary focus:ring-secondary"
              />
              {option.label}
            </label>
          ))}
        </div>
      </div>

      <div className="mt-4">
        <p className="text-xs font-medium text-slate-500">Tags</p>
        <div className="mt-1.5 flex flex-wrap gap-2">
          {tags.length === 0 && <p className="text-xs text-slate-400">Noch keine Tags vergeben.</p>}
          {tags.map((tag) => (
            <button
              key={tag}
              type="button"
              onClick={() => onToggleTag(tag)}
              className={`rounded-full px-2.5 py-1 text-xs font-medium transition-colors ${
                selectedTags.has(tag)
                  ? "bg-secondary text-white"
                  : "bg-secondary/10 text-secondary hover:bg-secondary/20"
              }`}
            >
              {tag}
            </button>
          ))}
        </div>
      </div>

      <div className="mt-4">
        <label className="text-xs font-medium text-slate-500">Zeitraum</label>
        <div
          title="Zeitraum-Filter folgt in einer späteren Phase"
          className="mt-1.5 flex cursor-not-allowed items-center gap-2 rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-400"
        >
          <Calendar size={16} strokeWidth={1.8} />
          Alle Daten
        </div>
      </div>
    </section>
  );
}
