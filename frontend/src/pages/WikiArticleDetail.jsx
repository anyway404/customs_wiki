import { ArrowLeft, Pencil, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import SearchResultCard from "../components/search/SearchResultCard";
import UploadDialog from "../components/documents/UploadDialog";

const WIKI_DOCUMENTS_FOLDER = "Wissensdatenbank";

function formatDate(isoDateTime) {
  return new Date(isoDateTime).toLocaleDateString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
}

export default function WikiArticleDetail() {
  const { articleId } = useParams();
  const navigate = useNavigate();
  const [article, setArticle] = useState(null);
  const [notFound, setNotFound] = useState(false);
  const [loadError, setLoadError] = useState(null);
  const [openMessage, setOpenMessage] = useState(null);

  const loadArticle = useCallback(async () => {
    setNotFound(false);
    setLoadError(null);
    try {
      const response = await fetch(`/api/wiki/${articleId}`);
      if (response.status === 404) {
        setNotFound(true);
        return;
      }
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Artikel konnte nicht geladen werden.");
      setArticle(data);
    } catch (err) {
      setLoadError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }, [articleId]);

  useEffect(() => {
    loadArticle();
  }, [loadArticle]);

  async function handleDelete() {
    const confirmed = window.confirm(`Artikel "${article.title}" wirklich löschen?`);
    if (!confirmed) return;
    try {
      const response = await fetch(`/api/wiki/${articleId}`, { method: "DELETE" });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Artikel konnte nicht gelöscht werden.");
      navigate("/wissen");
    } catch (err) {
      setLoadError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }

  // After a drag-and-drop upload into the shared "Wissensdatenbank" folder,
  // link the newly created document to this article — keeping every
  // already-linked document plus the new one, matching the "replace all"
  // shape the backend expects (same pattern as tag assignment).
  async function handleUploaded(uploaded) {
    const existingIds = (article.documents ?? []).map((doc) => doc.id);
    const documentIds = uploaded?.id ? [...existingIds, uploaded.id] : existingIds;
    try {
      const response = await fetch(`/api/wiki/${articleId}/documents`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ documentIds }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokument konnte nicht verknüpft werden.");
      setArticle(data);
    } catch (err) {
      setLoadError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    }
  }

  async function handleOpenDocument(document) {
    setOpenMessage(null);
    try {
      const response = await fetch("/api/documents/open", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ path: document.path }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokument konnte nicht geöffnet werden.");
      setOpenMessage({ type: "success", text: `„${document.name}“ wird geöffnet …` });
    } catch (err) {
      setOpenMessage({ type: "error", text: err.message });
    }
    setTimeout(() => setOpenMessage(null), 5000);
  }

  if (notFound) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-slate-500">Artikel nicht gefunden.</p>
        <Link to="/wissen" className="text-sm font-medium text-secondary hover:underline">
          Zurück zur Wissensdatenbank
        </Link>
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm text-red-600">{loadError}</p>
        <Link to="/wissen" className="text-sm font-medium text-secondary hover:underline">
          Zurück zur Wissensdatenbank
        </Link>
      </div>
    );
  }

  if (!article) {
    return <div className="p-8 text-sm text-slate-400">Lädt …</div>;
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <Link
        to="/wissen"
        className="flex w-fit items-center gap-1.5 text-sm font-medium text-slate-500 transition-colors hover:text-primary"
      >
        <ArrowLeft size={16} strokeWidth={1.8} />
        Zurück zur Wissensdatenbank
      </Link>

      <section className="max-w-3xl rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
        <div className="flex items-start justify-between gap-4">
          <div>
            <span className="rounded-full bg-secondary/10 px-2.5 py-1 text-xs font-medium text-secondary">
              {article.category}
            </span>
            <h1 className="mt-3 text-xl font-semibold text-slate-800">{article.title}</h1>
            <p className="mt-1 text-xs text-slate-400">Aktualisiert: {formatDate(article.updatedAt)}</p>
          </div>
          <div className="flex shrink-0 items-center gap-1 text-slate-400">
            <button
              type="button"
              onClick={() => navigate(`/wissen/${article.id}/bearbeiten`)}
              title="Bearbeiten"
              className="rounded-md p-1.5 hover:bg-surface hover:text-primary"
            >
              <Pencil size={18} strokeWidth={1.8} />
            </button>
            <button
              type="button"
              onClick={handleDelete}
              title="Löschen"
              className="rounded-md p-1.5 hover:bg-red-50 hover:text-red-600"
            >
              <Trash2 size={18} strokeWidth={1.8} />
            </button>
          </div>
        </div>

        <div className="mt-5 whitespace-pre-line text-sm leading-relaxed text-slate-600">
          {article.content}
        </div>
      </section>

      <section className="max-w-3xl rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-slate-800">Anhänge</h2>
          <span className="text-sm text-slate-400">{(article.documents ?? []).length} Dokumente</span>
        </div>
        <p className="mt-1 text-xs text-slate-400">
          Zollentscheide, Sitzungsprotokolle oder andere nicht kundenspezifische Dokumente, die zu
          diesem Artikel gehören.
        </p>

        <div className="mt-3">
          <UploadDialog
            fixedCustomer={{ folderName: WIKI_DOCUMENTS_FOLDER, name: WIKI_DOCUMENTS_FOLDER }}
            onUploaded={handleUploaded}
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
          {(article.documents ?? []).length === 0 && (
            <p className="py-8 text-center text-sm text-slate-400">
              Noch keine Dokumente zu diesem Artikel hochgeladen.
            </p>
          )}
          {(article.documents ?? []).map((document) => (
            <SearchResultCard
              key={document.id}
              document={document}
              customerName={WIKI_DOCUMENTS_FOLDER}
              onOpen={handleOpenDocument}
              onChanged={() => loadArticle()}
            />
          ))}
        </div>
      </section>
    </div>
  );
}
