import { CheckCircle2, Plus, UploadCloud, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

const ACCEPTED_EXTENSIONS = [".pdf", ".doc", ".docx", ".xls", ".xlsx", ".eml", ".txt"];

function formatSize(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

function emptyForm(fixedCustomer) {
  return {
    file: null,
    customerFolder: fixedCustomer?.folderName ?? "",
    tags: [],
    tagInput: "",
    description: "",
  };
}

// Upload panel modeled on the reference design: a dropzone, then
// "Dokumentinformationen" (customer, tags as chips, description), then a
// single "Dokument speichern" action that uploads everything in one
// request — no separate draft/staging step, since the backend doesn't have
// one and building one wasn't asked for beyond the visual reference.
export default function UploadDialog({ customers = [], fixedCustomer = null, onUploaded }) {
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState(() => emptyForm(fixedCustomer));
  const [dragOver, setDragOver] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState(null);
  const [success, setSuccess] = useState(null);
  const [tagSuggestions, setTagSuggestions] = useState([]);
  const fileInputRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    fetch("/api/tags")
      .then((response) => response.json())
      .then((data) => setTagSuggestions((data.tags ?? []).map((tag) => tag.name)))
      .catch(() => {});
  }, [open]);

  function reset() {
    setForm(emptyForm(fixedCustomer));
    setError(null);
  }

  function pickFile(file) {
    setError(null);
    setSuccess(null);
    setForm((current) => ({ ...current, file }));
  }

  function handleDrop(event) {
    event.preventDefault();
    setDragOver(false);
    const file = event.dataTransfer.files?.[0];
    if (file) pickFile(file);
  }

  function addTag(rawTag) {
    const tag = rawTag.trim();
    if (!tag) return;
    setForm((current) =>
      current.tags.includes(tag) ? current : { ...current, tags: [...current.tags, tag], tagInput: "" },
    );
  }

  function removeTag(tag) {
    setForm((current) => ({ ...current, tags: current.tags.filter((t) => t !== tag) }));
  }

  async function handleSubmit(event) {
    event.preventDefault();
    if (!form.file) {
      setError("Bitte zuerst eine Datei auswählen.");
      return;
    }
    if (!form.customerFolder) {
      setError("Bitte einen Kunden zuordnen.");
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const body = new FormData();
      body.append("file", form.file);
      body.append("customer", form.customerFolder);
      body.append("tags", form.tags.join(","));
      body.append("description", form.description);

      const response = await fetch("/api/documents/upload", { method: "POST", body });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Upload fehlgeschlagen.");

      setSuccess(`„${data.name}“ wurde hochgeladen und ist jetzt durchsuchbar.`);
      reset();
      onUploaded?.(data);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setSubmitting(false);
    }
  }

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex items-center gap-1.5 self-start rounded-lg border border-dashed border-slate-300 px-3 py-2 text-sm font-medium text-slate-600 transition-colors hover:border-secondary hover:text-secondary"
      >
        <UploadCloud size={16} strokeWidth={1.8} />
        Dokument hochladen
      </button>
    );
  }

  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-semibold text-slate-800">Neues Dokument hinzufügen</h2>
        <button
          type="button"
          onClick={() => {
            setOpen(false);
            reset();
          }}
          className="rounded-md p-1 text-slate-400 transition-colors hover:bg-surface hover:text-slate-600"
        >
          <X size={18} strokeWidth={1.8} />
        </button>
      </div>

      <form onSubmit={handleSubmit} className="mt-4 flex flex-col gap-4">
        <div
          onDragOver={(event) => {
            event.preventDefault();
            setDragOver(true);
          }}
          onDragLeave={() => setDragOver(false)}
          onDrop={handleDrop}
          className={`flex flex-col items-center gap-2 rounded-xl border-2 px-6 py-8 text-center transition-colors ${
            dragOver
              ? "border-dashed border-secondary bg-secondary/5"
              : form.file
                ? "border-solid border-emerald-300 bg-emerald-50"
                : "border-dashed border-slate-200"
          }`}
        >
          {form.file ? (
            <>
              <CheckCircle2 size={28} strokeWidth={1.5} className="text-emerald-600" />
              <p className="text-sm font-semibold text-slate-800">{form.file.name}</p>
              <p className="text-xs text-emerald-700">
                {formatSize(form.file.size)} · Datei übernommen, bereit zum Speichern
              </p>
              <div className="mt-1 flex gap-2">
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  className="rounded-md bg-surface px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-200"
                >
                  Andere Datei wählen
                </button>
                <button
                  type="button"
                  onClick={() => pickFile(null)}
                  className="rounded-md bg-surface px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-200"
                >
                  Entfernen
                </button>
              </div>
            </>
          ) : (
            <>
              <UploadCloud size={28} strokeWidth={1.5} className="text-secondary" />
              <p className="text-sm font-medium text-slate-700">Datei hier ablegen</p>
              <p className="text-xs text-slate-400">PDF, Word, Excel, E-Mail und weitere Formate</p>
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                className="mt-1 rounded-md bg-surface px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-200"
              >
                Datei auswählen
              </button>
            </>
          )}
          <input
            ref={fileInputRef}
            type="file"
            accept={ACCEPTED_EXTENSIONS.join(",")}
            className="hidden"
            onChange={(event) => pickFile(event.target.files?.[0] ?? null)}
          />
        </div>

        <div>
          <p className="text-sm font-semibold text-slate-700">Dokumentinformationen</p>

          {!fixedCustomer && (
            <div className="mt-3">
              <label className="text-xs font-medium text-slate-500">Kunde zuordnen *</label>
              <select
                value={form.customerFolder}
                onChange={(event) => setForm((current) => ({ ...current, customerFolder: event.target.value }))}
                className="mt-1 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
              >
                <option value="">Bitte wählen …</option>
                {customers.map((customer) => (
                  <option key={customer.folderName} value={customer.folderName}>
                    {customer.name}
                    {customer.number ? ` – ${customer.number}` : ""}
                  </option>
                ))}
              </select>
            </div>
          )}

          <div className="mt-3">
            <label className="text-xs font-medium text-slate-500">Tags</label>
            <div className="mt-1.5 flex flex-wrap items-center gap-2">
              {form.tags.map((tag) => (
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
                list="tag-suggestions"
                value={form.tagInput}
                onChange={(event) => setForm((current) => ({ ...current, tagInput: event.target.value }))}
                onKeyDown={(event) => {
                  if (event.key === "Enter" || event.key === ",") {
                    event.preventDefault();
                    addTag(form.tagInput);
                  }
                }}
                placeholder="Tag eingeben, Enter druecken"
                className="w-40 rounded-full border border-dashed border-slate-300 px-2.5 py-1 text-xs outline-none focus:border-secondary"
              />
              <datalist id="tag-suggestions">
                {tagSuggestions.map((tag) => (
                  <option key={tag} value={tag} />
                ))}
              </datalist>
              <button
                type="button"
                onClick={() => addTag(form.tagInput)}
                className="flex items-center gap-1 rounded-full bg-surface px-2.5 py-1 text-xs font-medium text-slate-500 hover:bg-slate-200"
              >
                <Plus size={12} strokeWidth={2} />
                Tag hinzufügen
              </button>
            </div>

            {tagSuggestions.length > 0 && (
              <div className="mt-2">
                <p className="text-xs text-slate-400">Vorhandene Tags (aus Tags &amp; Kategorien):</p>
                <div className="mt-1 flex flex-wrap gap-1.5">
                  {tagSuggestions.map((tag) => {
                    const selected = form.tags.includes(tag);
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
              </div>
            )}
          </div>

          <div className="mt-3">
            <label className="text-xs font-medium text-slate-500">Beschreibung / Hinweise</label>
            <textarea
              value={form.description}
              onChange={(event) => setForm((current) => ({ ...current, description: event.target.value }))}
              rows={2}
              placeholder="Kurze Beschreibung des Dokuments …"
              className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-secondary"
            />
          </div>
        </div>

        {error && <p className="text-sm text-red-600">{error}</p>}
        {success && <p className="text-sm text-emerald-600">{success}</p>}

        <button
          type="submit"
          disabled={submitting}
          className="rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light disabled:opacity-60"
        >
          {submitting ? "Wird gespeichert …" : "Dokument speichern"}
        </button>
      </form>
    </section>
  );
}
