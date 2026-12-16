import { Search } from "lucide-react";
import { useEffect, useRef } from "react";

export default function TopBar({ value, onChange }) {
  const inputRef = useRef(null);

  useEffect(() => {
    function handleKeyDown(event) {
      const isShortcut = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k";
      if (isShortcut) {
        event.preventDefault();
        inputRef.current?.focus();
      }
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, []);

  return (
    <header className="flex items-center gap-4 border-b border-slate-200 bg-white px-8 py-4">
      <div className="relative flex-1 max-w-2xl">
        <Search
          size={18}
          strokeWidth={1.8}
          className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400"
        />
        <input
          ref={inputRef}
          type="text"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          placeholder="Suche nach Kunden, Dokumenten, Begriffen …"
          className="w-full rounded-lg border border-slate-200 bg-surface py-2.5 pl-10 pr-16 text-sm text-slate-700 outline-none transition-colors focus:border-secondary focus:bg-white"
        />
        <kbd className="absolute right-3 top-1/2 -translate-y-1/2 rounded border border-slate-300 bg-white px-1.5 py-0.5 text-xs text-slate-400">
          Ctrl + K
        </kbd>
      </div>

      <div className="ml-auto flex h-9 w-9 items-center justify-center rounded-full bg-primary text-sm font-medium text-white">
        KH
      </div>
    </header>
  );
}
