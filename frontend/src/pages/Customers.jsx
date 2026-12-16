import { Plus, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import CustomerCard from "../components/customers/CustomerCard";
import CustomerFormDialog from "../components/customers/CustomerFormDialog";

export default function Customers() {
  const [query, setQuery] = useState("");
  const [customers, setCustomers] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [showNewCustomer, setShowNewCustomer] = useState(false);
  const navigate = useNavigate();

  const loadCustomers = useCallback(async () => {
    setLoading(true);
    try {
      const response = await fetch("/api/customers");
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Kunden konnten nicht geladen werden.");
      setCustomers(data.customers ?? []);
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar. Läuft der Go-Server auf Port 8090?" : err.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCustomers();
  }, [loadCustomers]);

  const filteredCustomers = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return customers;
    return customers.filter((customer) =>
      [customer.name, customer.number, customer.city, customer.contact, customer.email]
        .join(" ")
        .toLowerCase()
        .includes(q),
    );
  }, [customers, query]);

  function handleCreated(customer) {
    setShowNewCustomer(false);
    loadCustomers();
    navigate(`/kunden/${customer.id}`);
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-primary">Kundenverwaltung</h1>
          <p className="mt-1 text-sm text-slate-500">
            {customers.length} Kunden · Profile mit Kontaktdaten, Dokumenten und Hinweisen
          </p>
        </div>
        <button
          type="button"
          onClick={() => setShowNewCustomer(true)}
          className="flex shrink-0 items-center gap-1.5 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light"
        >
          <Plus size={16} strokeWidth={2} />
          Neuer Kunde
        </button>
      </div>

      <div className="relative max-w-md">
        <Search
          size={18}
          strokeWidth={1.8}
          className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"
        />
        <input
          type="text"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Kunde suchen (Name, Ort, Nummer, Ansprechpartner) …"
          className="w-full rounded-lg border border-slate-200 bg-white py-2.5 pl-10 pr-4 text-sm text-slate-700 outline-none transition-colors focus:border-secondary"
        />
      </div>

      {error && (
        <div className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{error}</div>
      )}

      {!error && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {filteredCustomers.map((customer) => (
            <CustomerCard key={customer.id} customer={customer} documentCount={customer.documentCount} />
          ))}
          {!loading && filteredCustomers.length === 0 && (
            <p className="col-span-full py-8 text-center text-sm text-slate-400">Keine Kunden gefunden.</p>
          )}
        </div>
      )}

      {showNewCustomer && (
        <CustomerFormDialog onClose={() => setShowNewCustomer(false)} onSaved={handleCreated} />
      )}
    </div>
  );
}
