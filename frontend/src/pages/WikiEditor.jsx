import { ArrowLeft } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { wikiCategories } from "../constants/wikiCategories";

export default function WikiEditor() {
  const { articleId } = useParams();
  const navigate = useNavigate();
  const isEditing = Boolean(articleId);

  const [title, setTitle] = useState("");
  const [category, setCategory] = useState(wikiCategories[0]);
  const [content, setContent] = useState("");
  const [loading, setLoading] = useState(isEditing);
  const [notFound, setNotFound] = useState(false);
  const [error, setError] = useState(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!isEditing) return;
    fetch(`/api/wiki/${articleId}`)
      .then(async (response) => {
        if (response.status === 404) {
          setNotFound(true);
          return;
        }
        const data = await response.json();
        if (!response.ok) throw new Error(data.error || "Artikel konnte nicht geladen werden.");
        setTitle(data.title);
        setCategory(data.category);
        setContent(data.content);
      })
      .catch((err) => setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message))
      .finally(() => setLoading(false));
  }, [articleId, isEditing]);

  if (isEditing && notFound) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-slate-500">Artikel nicht gefunden.</p>
        <Link to="/wissen" className="text-sm font-medium text-secondary hover:underline">
          Zurück zur Wissensdatenbank
        </Link>
      </div>
    );
  }

  if (loading) {
    return <div className="p-8 text-sm text-slate-400">Lädt …</div>;
  }

  async function handleSubmit(event) {
    event.preventDefault();
    if (!title.trim()) {
      setError("Titel darf nicht leer sein.");
      return;
    }
    if (!content.trim()) {
      setError("Inhalt darf nicht leer sein.");
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const response = await fetch(isEditing ? `/api/wiki/${articleId}` : "/api/wiki", {
        method: isEditing ? "PUT" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ title: title.trim(), category, content }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Artikel konnte nicht gespeichert werden.");
      navigate(`/wissen/${data.id}`);
    } catch (err) {
      setError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
      setSubmitting(false);
    }
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <Link
        to={isEditing ? `/wissen/${articleId}` : "/wissen"}
        className="flex w-fit items-center gap-1.5 text-sm font-medium text-slate-500 transition-colors hover:text-primary"
      >
        <ArrowLeft size={16} strokeWidth={1.8} />
        Abbrechen
      </Link>

      <form
        onSubmit={handleSubmit}
        className="flex max-w-2xl flex-col gap-4 rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
      >
        <h1 className="text-lg font-semibold text-primary">
          {isEditing ? "Artikel bearbeiten" : "Neuer Artikel"}
        </h1>

        <div>
          <label className="text-xs font-medium text-slate-500">Titel</label>
          <input
            type="text"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="z. B. Ablauf einer Zollanmeldung"
            className="mt-1.5 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
          />
        </div>

        <div>
          <label className="text-xs font-medium text-slate-500">Kategorie</label>
          <select
            value={category}
            onChange={(event) => setCategory(event.target.value)}
            className="mt-1.5 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
          >
            {wikiCategories.map((cat) => (
              <option key={cat} value={cat}>
                {cat}
              </option>
            ))}
          </select>
        </div>

        <div>
          <label className="text-xs font-medium text-slate-500">Inhalt</label>
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            rows={10}
            placeholder="Beschreibe den Ablauf, die Anweisung oder die Information …"
            className="mt-1.5 w-full rounded-lg border border-slate-200 bg-surface px-3 py-2 text-sm text-slate-700 outline-none focus:border-secondary"
          />
        </div>

        {error && <p className="text-xs text-red-600">{error}</p>}

        <div className="flex justify-end gap-2">
          <button
            type="submit"
            disabled={submitting}
            className="rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light disabled:opacity-60"
          >
            {submitting ? "Wird gespeichert …" : isEditing ? "Speichern" : "Erstellen"}
          </button>
        </div>
      </form>

      {!isEditing && (
        <p className="max-w-2xl rounded-lg bg-surface px-4 py-3 text-xs text-slate-400">
          Dateien wie Zollentscheide oder Sitzungsprotokolle können nach dem Erstellen auf der
          Artikelseite per Drag &amp; Drop angehängt werden.
        </p>
      )}
    </div>
  );
}
