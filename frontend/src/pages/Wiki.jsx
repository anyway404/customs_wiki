import { AlertTriangle, Plus, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import ArticleCard from "../components/wiki/ArticleCard";
import { wikiCategories } from "../constants/wikiCategories";

export default function Wiki() {
  const [articles, setArticles] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(null);
  const navigate = useNavigate();
  const [query, setQuery] = useState("");
  const [selectedCategory, setSelectedCategory] = useState("all");

  const loadArticles = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const response = await fetch("/api/wiki");
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Artikel konnten nicht geladen werden.");
      setArticles(data.articles ?? []);
    } catch (err) {
      setLoadError(err instanceof TypeError ? "Backend nicht erreichbar." : err.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadArticles();
  }, [loadArticles]);

  const filteredArticles = useMemo(() => {
    const q = query.trim().toLowerCase();
    return articles.filter((article) => {
      if (selectedCategory !== "all" && article.category !== selectedCategory) return false;
      if (q) {
        const haystack = `${article.title} ${article.content}`.toLowerCase();
        if (!haystack.includes(q)) return false;
      }
      return true;
    });
  }, [articles, query, selectedCategory]);

  return (
    <div className="flex flex-col gap-6 p-8">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-primary">Wissensdatenbank</h1>
          <p className="mt-1 text-sm text-slate-500">
            {articles.length} Artikel · Arbeitsanweisungen, Zollprozesse und interne Abläufe
          </p>
        </div>
        <button
          type="button"
          onClick={() => navigate("/wissen/neu")}
          className="flex shrink-0 items-center gap-1.5 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-primary-light"
        >
          <Plus size={16} strokeWidth={2} />
          Neuer Artikel
        </button>
      </div>

      {loadError && (
        <div className="flex items-center gap-2 rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">
          <AlertTriangle size={16} strokeWidth={1.8} />
          {loadError}
        </div>
      )}

      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="relative max-w-md flex-1">
          <Search
            size={18}
            strokeWidth={1.8}
            className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"
          />
          <input
            type="text"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Artikel durchsuchen …"
            className="w-full rounded-lg border border-slate-200 bg-white py-2.5 pl-10 pr-4 text-sm text-slate-700 outline-none transition-colors focus:border-secondary"
          />
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => setSelectedCategory("all")}
            className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
              selectedCategory === "all"
                ? "bg-primary text-white"
                : "bg-white text-slate-600 hover:bg-surface"
            }`}
          >
            Alle
          </button>
          {wikiCategories.map((category) => (
            <button
              key={category}
              type="button"
              onClick={() => setSelectedCategory(category)}
              className={`rounded-full px-3 py-1.5 text-sm font-medium transition-colors ${
                selectedCategory === category
                  ? "bg-primary text-white"
                  : "bg-white text-slate-600 hover:bg-surface"
              }`}
            >
              {category}
            </button>
          ))}
        </div>
      </div>

      <div className="flex flex-col gap-3">
        {!loading &&
          filteredArticles.map((article) => <ArticleCard key={article.id} article={article} />)}
        {!loading && filteredArticles.length === 0 && (
          <p className="py-8 text-center text-sm text-slate-400">Keine Artikel gefunden.</p>
        )}
      </div>
    </div>
  );
}
