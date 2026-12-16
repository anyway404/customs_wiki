import { ChevronRight, Zap } from "lucide-react";

const items = [
  { label: "Aktuelle Bewilligungen", term: "Bewilligung" },
  { label: "Wichtige Zollinstruktionen", term: "Zollinstruktion" },
  { label: "VOC Anforderungen", term: "VOC" },
];

export default function QuickAccess({ onSelectTerm }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center gap-2">
        <Zap size={16} strokeWidth={1.8} className="text-secondary" />
        <h2 className="text-base font-semibold text-slate-800">Schnellzugriff</h2>
      </div>

      <div className="mt-3 flex flex-col divide-y divide-slate-100">
        {items.map((item) => (
          <button
            key={item.label}
            type="button"
            onClick={() => onSelectTerm(item.term)}
            className="flex items-center justify-between py-2.5 text-left text-sm text-slate-600 transition-colors hover:text-primary"
          >
            {item.label}
            <ChevronRight size={16} strokeWidth={1.8} />
          </button>
        ))}
      </div>
    </section>
  );
}
