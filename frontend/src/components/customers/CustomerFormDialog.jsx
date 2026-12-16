import { X } from "lucide-react";
import { useState } from "react";

const fields = [
  { name: "number", label: "Kundennummer" },
  { name: "address", label: "Adresse" },
  { name: "city", label: "Ort" },
  { name: "contact", label: "Ansprechpartner" },
  { name: "email", label: "E-Mail", type: "email" },
  { name: "phone", label: "Telefon" },
];

function formFromCustomer(customer) {
  return {
    name: customer?.name ?? "",
    number: customer?.number ?? "",
    address: customer?.address ?? "",
    city: customer?.city ?? "",
    contact: customer?.contact ?? "",
    email: customer?.email ?? "",
    phone: customer?.phone ?? "",
    notes: customer?.notes ?? "",
  };
}

// Used both to create a new customer (no `customer` prop) and to edit an
// existing one (`customer` prop supplied, pre-fills the form and PUTs
// instead of POSTing). The customer's folder_name/id never changes here —
// only the editable profile fields — so existing documents stay linked.
export default function CustomerFormDialog({ customer = null, onClose, onSaved }) {
  const isEdit = Boolean(customer);
  const [form, setForm] = useState(() => formFromCustomer(customer));
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState(null);

  function update(field, value) {
    setForm((current) => ({ ...current, [field]: value }));
  }

  async function handleSubmit(event) {
    event.preventDefault();
    if (!form.name.trim()) {
      setError("Name ist erforderlich.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await fetch(isEdit ? `/api/customers/${customer.id}` : "/api/customers", {
        method: isEdit ? "PUT" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(form),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Kunde konnte nicht gespeichert werden.");
      onSaved(data);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
      <div className="w-full max-w-lg rounded-xl bg-white p-6 shadow-lg">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold text-slate-800">{isEdit ? "Kunde bearbeiten" : "Neuer Kunde"}</h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-slate-400 transition-colors hover:bg-surface hover:text-slate-600"
          >
            <X size={18} strokeWidth={1.8} />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 flex flex-col gap-3">
          <div>
            <label className="text-xs font-medium text-slate-500">Kundenname *</label>
            <input
              autoFocus
              type="text"
              value={form.name}
              onChange={(event) => update("name", event.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-secondary"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {fields.map((field) => (
              <div key={field.name}>
                <label className="text-xs font-medium text-slate-500">{field.label}</label>
                <input
                  type={field.type ?? "text"}
                  value={form[field.name]}
                  onChange={(event) => update(field.name, event.target.value)}
                  className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-secondary"
                />
              </div>
            ))}
          </div>

          <div>
            <label className="text-xs font-medium text-slate-500">Wichtige Hinweise</label>
            <textarea
              value={form.notes}
              onChange={(event) => update("notes", event.target.value)}
              rows={2}
              className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-secondary"
            />
          </div>

          {error && <p className="text-sm text-red-600">{error}</p>}

          <div className="mt-2 flex justify-end gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg px-4 py-2 text-sm font-medium text-slate-600 hover:bg-surface"
            >
              Abbrechen
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-light disabled:opacity-60"
            >
              {submitting ? "Wird gespeichert …" : isEdit ? "Änderungen speichern" : "Kunde anlegen"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
