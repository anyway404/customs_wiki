export default function Hero() {
  return (
    <div className="relative overflow-hidden rounded-2xl bg-gradient-to-br from-primary via-primary to-primary-light p-10 text-white shadow-sm">
      <div
        className="pointer-events-none absolute inset-y-0 right-0 w-1/2 opacity-30"
        style={{
          backgroundImage:
            "repeating-linear-gradient(135deg, rgba(255,255,255,0.15) 0px, rgba(255,255,255,0.15) 2px, transparent 2px, transparent 24px)",
        }}
      />
      <div className="relative">
        <h1 className="text-4xl font-bold tracking-tight">Customs Wiki</h1>
        <p className="mt-2 text-sm text-slate-200">
          Alle relevanten Kundeninformationen an einem Ort
        </p>
      </div>
    </div>
  );
}
