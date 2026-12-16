import { Building2 } from "lucide-react";
import { useNavigate } from "react-router-dom";

export default function CustomerOverview({ customer }) {
  const navigate = useNavigate();

  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <h2 className="text-base font-semibold text-slate-800">Kundenübersicht</h2>

      <div className="mt-4 flex items-center gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-secondary/10">
          <Building2 size={20} strokeWidth={1.8} className="text-secondary" />
        </div>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-semibold text-slate-800">{customer.name}</p>
          <p className="text-xs text-slate-500">Kundennummer: {customer.number}</p>
        </div>
      </div>

      <button
        type="button"
        onClick={() => navigate(`/kunden/${customer.id}`)}
        className="mt-4 w-full rounded-lg border border-slate-200 py-2 text-sm font-medium text-slate-600 transition-colors hover:bg-surface"
      >
        Details anzeigen →
      </button>
    </section>
  );
}
