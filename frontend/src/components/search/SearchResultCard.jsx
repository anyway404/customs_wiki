import { AlertTriangle, ChevronRight, ExternalLink, Pencil } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import DocumentEditDialog from "../documents/DocumentEditDialog";
import DocumentTypeIcon from "../documents/DocumentTypeIcon";

function formatDate(isoDateTime) {
  return new Date(isoDateTime).toLocaleDateString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
}

// The backend wraps matched search terms in \x01...\x02 control characters
// rather than HTML tags, specifically so this can stay plain React text
// rendering (safe) instead of dangerouslySetInnerHTML (unsafe — snippet
// text comes from indexed document content, e.g. email bodies, which is
// not trusted input).
function renderSnippet(snippet) {
  if (!snippet) return null;
  return snippet.split(/[]/).map((part, index) =>
    index % 2 === 1 ? (
      <mark key={index} className="rounded bg-amber-200 px-0.5 text-slate-900">
        {part}
      </mark>
    ) : (
      <span key={index}>{part}</span>
    ),
  );
}

export default function SearchResultCard({ document, customerId, customerName, onOpen, onChanged }) {
  const [showEdit, setShowEdit] = useState(false);

  return (
    <div className="flex items-start gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
      <DocumentTypeIcon type={document.type} />

      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <p className="truncate text-sm font-semibold text-slate-800">{document.name}</p>
          {(document.tags ?? []).map((tag) => (
            <span
              key={tag}
              className="rounded-full bg-secondary/10 px-2 py-0.5 text-xs font-medium text-secondary"
            >
              {tag}
            </span>
          ))}
        </div>
        <p className="mt-1 text-xs text-slate-500">
          Kunde:{" "}
          {customerId ? (
            <Link to={`/kunden/${customerId}`} className="font-medium text-secondary hover:underline">
              {customerName}
            </Link>
          ) : (
            customerName
          )}
          <span className="mx-1.5">•</span> {formatDate(document.modifiedAt)}
        </p>
        {document.description && <p className="mt-1 text-sm text-slate-600">{document.description}</p>}
        {document.snippet && (
          <p className="mt-1.5 text-sm text-slate-500">{renderSnippet(document.snippet)}</p>
        )}
        {!document.available && (
          <p className="mt-1 flex items-center gap-1 text-xs font-medium text-amber-600">
            <AlertTriangle size={12} strokeWidth={2} />
            Nur als Cloud-Platzhalter vorhanden – nicht lokal verfügbar
          </p>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-1 text-slate-400">
        {document.id != null && (
          <button
            type="button"
            onClick={() => setShowEdit(true)}
            title="Dokument bearbeiten"
            className="rounded-md p-1.5 transition-colors hover:bg-surface hover:text-primary"
          >
            <Pencil size={16} strokeWidth={1.8} />
          </button>
        )}
        <button
          type="button"
          onClick={() => onOpen(document)}
          disabled={!document.available}
          title={document.available ? "Dokument öffnen" : "Datei ist nicht lokal verfügbar"}
          className="rounded-md p-1.5 transition-colors hover:bg-surface hover:text-primary disabled:cursor-not-allowed disabled:opacity-40"
        >
          <ExternalLink size={16} strokeWidth={1.8} />
        </button>
        <ChevronRight size={18} strokeWidth={1.8} />
      </div>

      {showEdit && (
        <DocumentEditDialog
          document={document}
          onClose={() => setShowEdit(false)}
          onSaved={() => {
            setShowEdit(false);
            onChanged?.();
          }}
        />
      )}
    </div>
  );
}
