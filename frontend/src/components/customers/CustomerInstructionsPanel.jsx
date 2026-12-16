import { BookOpen } from "lucide-react";

export default function CustomerInstructionsPanel({ instructions }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center gap-2">
        <BookOpen size={16} strokeWidth={1.8} className="text-secondary" />
        <h2 className="text-base font-semibold text-slate-800">Verknüpfte Arbeitsanweisungen</h2>
      </div>

      {instructions.length === 0 ? (
        <p className="mt-3 text-sm text-slate-400">Keine Arbeitsanweisungen verknüpft.</p>
      ) : (
        <ul className="mt-3 flex flex-col divide-y divide-slate-100">
          {instructions.map((title) => (
            <li key={title} className="py-2 text-sm text-slate-600">
              {title}
            </li>
          ))}
        </ul>
      )}

      <p className="mt-3 rounded-lg bg-surface px-3 py-2 text-xs text-slate-400">
        Verlinkung zu vollständigen Artikeln folgt mit der Wissensdatenbank (Phase 3+).
      </p>
    </section>
  );
}
