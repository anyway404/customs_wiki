import { Building2, ChevronRight, Mail, Phone } from "lucide-react";
import { useNavigate } from "react-router-dom";

export default function CustomerCard({ customer, documentCount }) {
  const navigate = useNavigate();

  return (
    <button
      type="button"
      onClick={() => navigate(`/kunden/${customer.id}`)}
      className="flex flex-col gap-3 rounded-xl border border-slate-200 bg-white p-5 text-left shadow-sm transition-shadow hover:shadow-md"
    >
      <div className="flex items-start justify-between">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-secondary/10">
            <Building2 size={20} strokeWidth={1.8} className="text-secondary" />
          </div>
          <div>
            <p className="text-sm font-semibold text-slate-800">{customer.name}</p>
            <p className="text-xs text-slate-500">
              Kundennummer: {customer.number}
              {customer.city && <span> · {customer.city}</span>}
            </p>
          </div>
        </div>
        <ChevronRight size={18} strokeWidth={1.8} className="shrink-0 text-slate-300" />
      </div>

      <div className="flex flex-col gap-1 text-xs text-slate-500">
        <span className="flex items-center gap-1.5">
          <Mail size={13} strokeWidth={1.8} />
          {customer.email}
        </span>
        <span className="flex items-center gap-1.5">
          <Phone size={13} strokeWidth={1.8} />
          {customer.phone}
        </span>
      </div>

      <div className="mt-1 border-t border-slate-100 pt-2 text-xs text-slate-400">
        {documentCount} {documentCount === 1 ? "Dokument" : "Dokumente"} zugeordnet
      </div>
    </button>
  );
}
