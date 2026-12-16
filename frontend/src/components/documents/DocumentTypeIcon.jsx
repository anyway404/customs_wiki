import { File, FileSpreadsheet, FileText, Mail } from "lucide-react";

const typeMeta = {
  pdf: { icon: FileText, color: "text-red-600", bg: "bg-red-50" },
  word: { icon: FileText, color: "text-blue-600", bg: "bg-blue-50" },
  excel: { icon: FileSpreadsheet, color: "text-emerald-600", bg: "bg-emerald-50" },
  email: { icon: Mail, color: "text-amber-600", bg: "bg-amber-50" },
  other: { icon: File, color: "text-slate-500", bg: "bg-slate-100" },
};

export default function DocumentTypeIcon({ type }) {
  const meta = typeMeta[type] ?? typeMeta.other;
  const Icon = meta.icon;
  return (
    <div className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-lg ${meta.bg}`}>
      <Icon size={18} strokeWidth={1.8} className={meta.color} />
    </div>
  );
}
