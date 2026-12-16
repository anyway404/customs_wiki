import { ChevronRight, FileText, Paperclip } from "lucide-react";
import { useNavigate } from "react-router-dom";

function formatDate(isoDateTime) {
  return new Date(isoDateTime).toLocaleDateString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
}

function excerpt(content) {
  const firstLine = content.split("\n").find((line) => line.trim().length > 0) ?? "";
  return firstLine.length > 140 ? `${firstLine.slice(0, 140)}…` : firstLine;
}

export default function ArticleCard({ article }) {
  const navigate = useNavigate();

  return (
    <button
      type="button"
      onClick={() => navigate(`/wissen/${article.id}`)}
      className="flex items-start gap-3 rounded-xl border border-slate-200 bg-white p-4 text-left shadow-sm transition-shadow hover:shadow-md"
    >
      <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-secondary/10">
        <FileText size={18} strokeWidth={1.8} className="text-secondary" />
      </div>

      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <p className="truncate text-sm font-semibold text-slate-800">{article.title}</p>
          <span className="rounded-full bg-surface px-2 py-0.5 text-xs font-medium text-slate-500">
            {article.category}
          </span>
        </div>
        <p className="mt-1 flex items-center gap-1.5 text-xs text-slate-400">
          Aktualisiert: {formatDate(article.updatedAt)}
          {article.documentCount > 0 && (
            <span className="flex items-center gap-0.5">
              <Paperclip size={12} strokeWidth={1.8} />
              {article.documentCount}
            </span>
          )}
        </p>
        <p className="mt-1.5 text-sm text-slate-500">{excerpt(article.content)}</p>
      </div>

      <ChevronRight size={18} strokeWidth={1.8} className="mt-2 shrink-0 text-slate-300" />
    </button>
  );
}
