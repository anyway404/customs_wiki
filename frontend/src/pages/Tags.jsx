import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import TagRow from "../components/tags/TagRow";

export default function Tags() {
  const [tagList, setTagList] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(null);
  const [newTagName, setNewTagName] = useState("");
  const [createError, setCreateError] = useState(null);

  const loadTags = useCallback(async () => {
    setLoading(true);
    try {
      const response = await fetch("/api/tags");
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Tags konnten nicht geladen werden.");
      setTagList(data.tags ?? []);
      setLoadError(null);
    } catch (err) {
      setLoadError(err instanceof TypeError ? "Backend nicht erreichbar. Läuft der Go-Server auf Port 8090?" : err.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadTags();
  }, [loadTags]);

  async function handleCreate(event) {
    event.preventDefault();
    const trimmed = newTagName.trim();
    if (!trimmed) {
      setCreateError("Name darf nicht leer sein.");
      return;
    }
    try {
      const response = await fetch("/api/tags", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: trimmed }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Tag konnte nicht angelegt werden.");
      setNewTagName("");
      setCreateError(null);
      loadTags();
    } catch (err) {
      setCreateError(err.message);
    }
  }

  async function handleRename(id, newName) {
    try {
      const response = await fetch(`/api/tags/${id}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: newName }),
      });
      const data = await response.json();
      if (!response.ok) return { error: data.error || "Tag konnte nicht umbenannt werden." };
      loadTags();
      return {};
    } catch {
      return { error: "Backend nicht erreichbar." };
    }
  }

  async function handleDelete(id) {
    const tag = tagList.find((entry) => entry.id === id);
    if (!tag) return;
    const confirmed = window.confirm(`Tag "${tag.name}" wirklich löschen? Er wird von allen Dokumenten entfernt.`);
    if (!confirmed) return;

    try {
      const response = await fetch(`/api/tags/${id}`, { method: "DELETE" });
      if (!response.ok) {
        const data = await response.json();
        throw new Error(data.error || "Tag konnte nicht gelöscht werden.");
      }
      loadTags();
    } catch (err) {
      setLoadError(err.message);
    }
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <div>
        <h1 className="text-xl font-semibold text-primary">Tags & Kategorien</h1>
        <p className="mt-1 text-sm text-slate-500">
          {tagList.length} Tags · Zentrale Verwaltung der Schlagwörter für Dokumente
        </p>
      </div>

      <form onSubmit={handleCreate} className="flex max-w-md items-start gap-2">
        <div className="flex-1">
          <input
            type="text"
            value={newTagName}
            onChange={(event) => {
              setNewTagName(event.target.value);
              setCreateError(null);
            }}
            placeholder="Neuer Tag, z. B. Dringend"
            className="w-full rounded-lg border border-slate-200 bg-white px-3 py-2.5 text-sm text-slate-700 outline-none transition-colors focus:border-secondary"
          />
          {createError && <p className="mt-1 text-xs text-red-600">{createError}</p>}
        </div>
        <button
          type="submit"
          className="flex items-center gap-1.5 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light"
        >
          <Plus size={16} strokeWidth={2} />
          Hinzufügen
        </button>
      </form>

      {loadError && <div className="max-w-2xl rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{loadError}</div>}

      <div className="flex max-w-2xl flex-col gap-2">
        {tagList.map((tag) => (
          <TagRow
            key={tag.id}
            tag={tag}
            documentCount={tag.documentCount}
            onRename={handleRename}
            onDelete={handleDelete}
          />
        ))}
        {!loading && !loadError && tagList.length === 0 && (
          <p className="py-8 text-center text-sm text-slate-400">Noch keine Tags vorhanden.</p>
        )}
      </div>
    </div>
  );
}
