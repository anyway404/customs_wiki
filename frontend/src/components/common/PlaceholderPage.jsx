export default function PlaceholderPage({ title, description, phase }) {
  return (
    <div className="flex h-full flex-col items-center justify-center p-8 text-center">
      <div className="max-w-md rounded-xl border border-dashed border-slate-300 bg-white p-8 shadow-sm">
        <h2 className="text-lg font-semibold text-primary">{title}</h2>
        <p className="mt-2 text-sm text-slate-500">{description}</p>
        <p className="mt-4 inline-block rounded-full bg-surface px-3 py-1 text-xs font-medium text-slate-500">
          Wird in {phase} umgesetzt
        </p>
      </div>
    </div>
  );
}
