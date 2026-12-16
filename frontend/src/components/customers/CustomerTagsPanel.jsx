import { Tags as TagsIcon } from "lucide-react";

export default function CustomerTagsPanel({ tags }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-center gap-2">
        <TagsIcon size={16} strokeWidth={1.8} className="text-secondary" />
        <h2 className="text-base font-semibold text-slate-800">Zugeordnete Tags</h2>
      </div>

      <div className="mt-3 flex flex-wrap gap-2">
        {tags.length === 0 && <p className="text-sm text-slate-400">Keine Tags vorhanden.</p>}
        {tags.map((tag) => (
          <span
            key={tag}
            className="rounded-full bg-secondary/10 px-2.5 py-1 text-xs font-medium text-secondary"
          >
            {tag}
          </span>
        ))}
      </div>
    </section>
  );
}
