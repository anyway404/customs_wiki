import { BookOpen, FolderOpen, Search, Tags, Users } from "lucide-react";
import { useNavigate } from "react-router-dom";

const cards = [
  {
    title: "Kundenverwaltung",
    description: "Kundendaten, Dokumente und wichtige Infos",
    icon: Users,
    to: "/kunden",
  },
  {
    title: "Dokumentenarchiv",
    description: "Alle Dokumente zentral und durchsuchbar",
    icon: FolderOpen,
    to: "/dokumente",
  },
  {
    title: "Tags & Kategorien",
    description: "Effizient organisieren mit Schlagwörtern",
    icon: Tags,
    to: "/tags",
  },
  {
    title: "Intelligente Suche",
    description: "Auch im Dokumenteninhalt (PDF, E-Mails, …)",
    icon: Search,
    scrollTo: "suchergebnisse",
  },
  {
    title: "Wissensdatenbank",
    description: "Anleitungen, Prozesse und hilfreiche Infos",
    icon: BookOpen,
    to: "/wissen",
  },
];

export default function FeatureCards() {
  const navigate = useNavigate();

  function handleClick(card) {
    if (card.scrollTo) {
      document.getElementById(card.scrollTo)?.scrollIntoView({ behavior: "smooth" });
    } else {
      navigate(card.to);
    }
  }

  return (
    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5">
      {cards.map((card) => (
        <button
          key={card.title}
          type="button"
          onClick={() => handleClick(card)}
          className="flex flex-col items-start gap-3 rounded-xl border border-slate-200 bg-white p-4 text-left shadow-sm transition-shadow hover:shadow-md"
        >
          <card.icon size={22} strokeWidth={1.8} className="text-primary" />
          <div>
            <p className="text-sm font-semibold text-slate-800">{card.title}</p>
            <p className="mt-0.5 text-xs text-slate-500">{card.description}</p>
          </div>
        </button>
      ))}
    </div>
  );
}
