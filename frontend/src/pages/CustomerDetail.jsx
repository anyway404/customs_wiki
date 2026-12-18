import { ArrowLeft } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { apiGet, openDocument } from "../api";
import CustomerDocumentsList from "../components/customers/CustomerDocumentsList";
import CustomerFormDialog from "../components/customers/CustomerFormDialog";
import CustomerInfoPanel from "../components/customers/CustomerInfoPanel";
import CustomerInstructionsPanel from "../components/customers/CustomerInstructionsPanel";
import CustomerTagsPanel from "../components/customers/CustomerTagsPanel";

export default function CustomerDetail() {
  const { customerId } = useParams();
  const [customer, setCustomer] = useState(null);
  const [customerDocuments, setCustomerDocuments] = useState([]);
  const [notFound, setNotFound] = useState(false);
  const [loadError, setLoadError] = useState(null);
  const [openMessage, setOpenMessage] = useState(null);
  const [showEdit, setShowEdit] = useState(false);

  const loadCustomer = useCallback(async () => {
    setNotFound(false);
    setLoadError(null);
    try {
      setCustomer(await apiGet(`/api/customers/${customerId}`, { errorMessage: "Kunde konnte nicht geladen werden." }));
    } catch (err) {
      if (err.status === 404) setNotFound(true);
      else setLoadError(err.message);
    }
  }, [customerId]);

  const loadDocuments = useCallback(async (folderName) => {
    try {
      const data = await apiGet(`/api/search?customer=${encodeURIComponent(folderName)}`);
      setCustomerDocuments(data.results ?? []);
    } catch {
      setCustomerDocuments([]);
    }
  }, []);

  useEffect(() => {
    loadCustomer();
  }, [loadCustomer]);

  useEffect(() => {
    if (customer?.folderName) loadDocuments(customer.folderName);
  }, [customer, loadDocuments]);

  const customerTags = useMemo(() => {
    const tagSet = new Set();
    customerDocuments.forEach((document) => (document.tags ?? []).forEach((tag) => tagSet.add(tag)));
    return Array.from(tagSet).sort();
  }, [customerDocuments]);

  async function handleOpenDocument(document) {
    setOpenMessage(null);
    try {
      await openDocument(document.path);
      setOpenMessage({ type: "success", text: `„${document.name}“ wird geöffnet …` });
    } catch (err) {
      setOpenMessage({ type: "error", text: err.message });
    }
    setTimeout(() => setOpenMessage(null), 5000);
  }

  if (notFound) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-slate-500">Kunde nicht gefunden.</p>
        <Link to="/kunden" className="text-sm font-medium text-secondary hover:underline">
          Zurück zur Kundenverwaltung
        </Link>
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-red-600">{loadError}</p>
        <Link to="/kunden" className="text-sm font-medium text-secondary hover:underline">
          Zurück zur Kundenverwaltung
        </Link>
      </div>
    );
  }

  if (!customer) {
    return <div className="p-8 text-sm text-slate-400">Lädt …</div>;
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <Link
        to="/kunden"
        className="flex w-fit items-center gap-1.5 text-sm font-medium text-slate-500 transition-colors hover:text-primary"
      >
        <ArrowLeft size={16} strokeWidth={1.8} />
        Zurück zur Kundenverwaltung
      </Link>

      <CustomerInfoPanel customer={customer} onEdit={() => setShowEdit(true)} />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <CustomerDocumentsList
            customer={customer}
            documents={customerDocuments}
            openMessage={openMessage}
            onOpenDocument={handleOpenDocument}
            onUploaded={() => loadDocuments(customer.folderName)}
          />
        </div>

        <div className="flex flex-col gap-6">
          <CustomerTagsPanel tags={customerTags} />
          <CustomerInstructionsPanel instructions={[]} />
        </div>
      </div>

      {showEdit && (
        <CustomerFormDialog
          customer={customer}
          onClose={() => setShowEdit(false)}
          onSaved={(updated) => {
            setCustomer(updated);
            setShowEdit(false);
          }}
        />
      )}
    </div>
  );
}
