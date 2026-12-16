import { Check, Pencil, Trash2, X } from "lucide-react";
import { useState } from "react";

export default function TagRow({ tag, documentCount, onRename, onDelete }) {
  const [isEditing, setIsEditing] = useState(false);
  const [draftName, setDraftName] = useState(tag.name);
  const [error, setError] = useState(null);

  function startEditing() {
    setDraftName(tag.name);
    setError(null);
    setIsEditing(true);
  }

  function cancelEditing() {
    setIsEditing(false);
    setError(null);
  }

  function saveEditing() {
    const trimmed = draftName.trim();
    if (!trimmed) {
      setError("Name darf nicht leer sein.");
      return;
    }
    const result = onRename(tag.id, trimmed);
    if (result?.error) {
      setError(result.error);
      return;
    }
    setIsEditing(false);
  }

  return (
    <div className="flex items-center gap-3 rounded-lg border border-slate-200 bg-white px-4 py-3">
      {isEditing ? (
        <div className="flex flex-1 items-center gap-2">
          <input
            autoFocus
            type="text"
            value={draftName}
            onChange={(event) => setDraftName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") saveEditing();
              if (event.key === "Escape") cancelEditing();
            }}
            className="flex-1 rounded-md border border-secondary bg-surface px-2.5 py-1.5 text-sm text-slate-700 outline-none"
          />
          {error && <span className="text-xs text-red-600">{error}</span>}
          <button
            type="button"
            onClick={saveEditing}
            title="Speichern"
            className="rounded-md p-1.5 text-emerald-600 hover:bg-emerald-50"
          >
            <Check size={16} strokeWidth={2} />
          </button>
          <button
            type="button"
            onClick={cancelEditing}
            title="Abbrechen"
            className="rounded-md p-1.5 text-slate-400 hover:bg-surface"
          >
            <X size={16} strokeWidth={2} />
          </button>
        </div>
      ) : (
        <>
          <span className="rounded-full bg-secondary/10 px-3 py-1 text-sm font-medium text-secondary">
            {tag.name}
          </span>
          <span className="text-xs text-slate-400">
            {documentCount} {documentCount === 1 ? "Dokument" : "Dokumente"}
          </span>
          <div className="ml-auto flex items-center gap-1 text-slate-400">
            <button
              type="button"
              onClick={startEditing}
              title="Umbenennen"
              className="rounded-md p-1.5 hover:bg-surface hover:text-primary"
            >
              <Pencil size={16} strokeWidth={1.8} />
            </button>
            <button
              type="button"
              onClick={() => onDelete(tag.id)}
              title="Löschen"
              className="rounded-md p-1.5 hover:bg-red-50 hover:text-red-600"
            >
              <Trash2 size={16} strokeWidth={1.8} />
            </button>
          </div>
        </>
      )}
    </div>
  );
}
