import { Building2, Mail, MapPin, Pencil, Phone, User } from "lucide-react";

export default function CustomerInfoPanel({ customer, onEdit }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-center gap-4">
          <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-full bg-secondary/10">
            <Building2 size={26} strokeWidth={1.8} className="text-secondary" />
          </div>
          <div>
            <h1 className="text-xl font-semibold text-slate-800">{customer.name}</h1>
            <p className="text-sm text-slate-500">Kundennummer: {customer.number}</p>
          </div>
        </div>
        {onEdit && (
          <button
            type="button"
            onClick={onEdit}
            className="flex shrink-0 items-center gap-1.5 rounded-lg border border-slate-200 px-3 py-1.5 text-sm font-medium text-slate-600 transition-colors hover:bg-surface hover:text-primary"
          >
            <Pencil size={14} strokeWidth={1.8} />
            Bearbeiten
          </button>
        )}
      </div>

      <dl className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="flex items-start gap-2.5">
          <MapPin size={16} strokeWidth={1.8} className="mt-0.5 shrink-0 text-slate-400" />
          <div>
            <dt className="text-xs text-slate-400">Adresse</dt>
            <dd className="text-sm text-slate-700">
              {customer.address}
              {customer.address && customer.city && <br />}
              {customer.city}
            </dd>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <User size={16} strokeWidth={1.8} className="mt-0.5 shrink-0 text-slate-400" />
          <div>
            <dt className="text-xs text-slate-400">Ansprechpartner</dt>
            <dd className="text-sm text-slate-700">{customer.contact}</dd>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <Mail size={16} strokeWidth={1.8} className="mt-0.5 shrink-0 text-slate-400" />
          <div>
            <dt className="text-xs text-slate-400">E-Mail</dt>
            <dd className="text-sm text-slate-700">{customer.email}</dd>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <Phone size={16} strokeWidth={1.8} className="mt-0.5 shrink-0 text-slate-400" />
          <div>
            <dt className="text-xs text-slate-400">Telefon</dt>
            <dd className="text-sm text-slate-700">{customer.phone}</dd>
          </div>
        </div>
      </dl>

      {customer.notes && (
        <div className="mt-5 rounded-lg bg-amber-50 p-3 text-sm text-amber-800">
          <p className="mb-1 text-xs font-medium uppercase tracking-wide text-amber-600">
            Wichtige Hinweise
          </p>
          {customer.notes}
        </div>
      )}
    </section>
  );
}
