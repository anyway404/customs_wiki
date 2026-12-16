import { Plus, X } from "lucide-react";
import { useEffect, useState } from "react";

// Edits an already-indexed document's customer assignment, tags, and
// description via PUT /api/documents/{id}. Reassigning the customer here
// actually moves the file on disk (handled server-side) — a document's
// customer is derived from which folder it lives in, so this is the only
// way to "move" one that survives the next reindex.
export default function DocumentEditDialog({ document, onClose, onSaved }) {
  const [customers, setCustomers] = useState([]);
  const [tagSuggestions, setTagSuggestions] = useState([]);
  const [customerFolder, setCustomerFolder] = useState(document.customer);
  const [tags, setTags] = useState(document.tags ?? []);
  const [tagInput, setTagInput] = useState("");
  const [description, setDescription] = useState(document.description ?? "");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState(null);

  useEffect(() => {
    fetch("/api/customers")
      .then((response) => response.json())
      .then((data) => setCustomers(data.customers ?? []))
      .catch(() => {});
    fetch("/api/tags")
      .then((response) => response.json())
      .then((data) => setTagSuggestions((data.tags ?? []).map((tag) => tag.name)))
      .catch(() => {});
  }, []);

  function addTag(rawTag) {
    const tag = rawTag.trim();
    if (!tag) return;
    setTags((current) => (current.includes(tag) ? current : [...current, tag]));
    setTagInput("");
  }

  function removeTag(tag) {
    setTags((current) => current.filter((t) => t !== tag));
  }

  async function handleSubmit(event) {
    event.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const response = await fetch(`/api/documents/${document.id}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ customer: customerFolder, tags, description }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokument konnte nicht gespeichert werden.");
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
          <h2 className="truncate text-lg font-semibold text-slate-800">{document.name}</h2>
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
            <label className="text-xs font-medium text-slate-500">Kunde zuordnen *</label>
            <select
              value={customerFolder}
              onChange={(event) => setCustomerFolder(event.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
            >
              {customers.map((customer) => (
                <option key={customer.folderName} value={customer.folderName}>
                  {customer.name}
                  {customer.number ? ` – ${customer.number}` : ""}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="text-xs font-medium text-slate-500">Tags</label>
            <div className="mt-1.5 flex flex-wrap items-center gap-2">
              {tags.map((tag) => (
                <span
                  key={tag}
                  className="flex items-center gap-1 rounded-full bg-secondary/10 px-2.5 py-1 text-xs font-medium text-secondary"
                >
                  {tag}
                  <button type="button" onClick={() => removeTag(tag)} className="hover:text-primary">
                    <X size={12} strokeWidth={2} />
                  </button>
                </span>
              ))}
              <input
                value={tagInput}
                onChange={(event) => setTagInput(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" || event.key === ",") {
                    event.preventDefault();
                    addTag(tagInput);
                  }
                }}
                placeholder="Tag eingeben, Enter druecken"
                className="w-40 rounded-full border border-dashed border-slate-300 px-2.5 py-1 text-xs outline-none focus:border-secondary"
              />
              <button
                type="button"
                onClick={() => addTag(tagInput)}
                className="flex items-center gap-1 rounded-full bg-surface px-2.5 py-1 text-xs font-medium text-slate-500 hover:bg-slate-200"
              >
                <Plus size={12} strokeWidth={2} />
                Tag hinzufügen
              </button>
            </div>

            {tagSuggestions.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {tagSuggestions.map((tag) => {
                  const selected = tags.includes(tag);
                  return (
                    <button
                      key={tag}
                      type="button"
                      onClick={() => (selected ? removeTag(tag) : addTag(tag))}
                      className={`rounded-full px-2.5 py-1 text-xs font-medium transition-colors ${
                        selected
                          ? "bg-secondary text-white"
                          : "bg-secondary/10 text-secondary hover:bg-secondary/20"
                      }`}
                    >
                      {tag}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <div>
            <label className="text-xs font-medium text-slate-500">Beschreibung / Hinweise</label>
            <textarea
              value={description}
              onChange={(event) => setDescription(event.target.value)}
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
              {submitting ? "Wird gespeichert …" : "Änderungen speichern"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
