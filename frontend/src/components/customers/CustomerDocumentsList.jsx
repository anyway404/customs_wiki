import SearchResultCard from "../search/SearchResultCard";
import UploadDialog from "../documents/UploadDialog";

export default function CustomerDocumentsList({ customer, documents, openMessage, onOpenDocument, onUploaded }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold text-slate-800">Zugeordnete Dokumente</h2>
        <span className="text-sm text-slate-400">{documents.length} Dokumente</span>
      </div>

      <div className="mt-3">
        <UploadDialog
          fixedCustomer={{ folderName: customer.folderName, name: customer.name }}
          onUploaded={onUploaded}
        />
      </div>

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
        {documents.length === 0 && (
          <p className="py-8 text-center text-sm text-slate-400">
            Für {customer.name} sind noch keine Dokumente indexiert.
          </p>
        )}
        {documents.map((document) => (
          <SearchResultCard
            key={document.id}
            document={document}
            customerName={customer.name}
            onOpen={onOpenDocument}
            onChanged={onUploaded}
          />
        ))}
      </div>
    </section>
  );
}
