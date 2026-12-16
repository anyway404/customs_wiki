const techStack = [
  { label: "Frontend", value: "React, Vite, Tailwind CSS, React Router, Lucide Icons" },
  { label: "Backend", value: "Go (REST API) — wird in Phase 1b ergänzt, sobald Go installiert ist" },
  { label: "Datenbank", value: "SQLite mit FTS5-Volltextsuche" },
  { label: "Status", value: "Prototyp — Phase 1 (Projektaufbau & Design)" },
];

export default function About() {
  return (
    <div className="mx-auto max-w-2xl p-8">
      <h2 className="text-xl font-semibold text-primary">Über Customs Wiki</h2>
      <p className="mt-2 text-sm text-slate-500">
        Interne Dokumenten- und Wissenssuche für die Zoll- und Speditionsabteilung. Kein CRM- oder
        Vertriebssystem.
      </p>

      <dl className="mt-6 divide-y divide-slate-200 rounded-xl border border-slate-200 bg-white shadow-sm">
        {techStack.map((item) => (
          <div key={item.label} className="flex flex-col gap-1 p-4 sm:flex-row sm:items-center sm:gap-4">
            <dt className="w-32 shrink-0 text-sm font-medium text-slate-700">{item.label}</dt>
            <dd className="text-sm text-slate-500">{item.value}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
