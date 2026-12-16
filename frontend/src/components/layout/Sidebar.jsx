import { BookOpen, FolderOpen, Home, Info, Settings, Tags, Users } from "lucide-react";
import { NavLink } from "react-router-dom";

const mainItems = [
  { to: "/", label: "Startseite", icon: Home, end: true },
  { to: "/kunden", label: "Kundenverwaltung", icon: Users },
  { to: "/dokumente", label: "Dokumentenarchiv", icon: FolderOpen },
  { to: "/tags", label: "Tags & Kategorien", icon: Tags },
  { to: "/wissen", label: "Wissensdatenbank", icon: BookOpen },
];

const bottomItems = [
  { to: "/einstellungen", label: "Einstellungen", icon: Settings },
  { to: "/ueber", label: "Über", icon: Info },
];

function NavItem({ to, label, icon: Icon, end }) {
  return (
    <NavLink
      to={to}
      end={end}
      className={({ isActive }) =>
        `flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition-colors ${
          isActive
            ? "bg-white/10 text-white"
            : "text-slate-300 hover:bg-white/5 hover:text-white"
        }`
      }
    >
      <Icon size={18} strokeWidth={1.8} />
      {label}
    </NavLink>
  );
}

export default function Sidebar() {
  return (
    <aside className="flex h-screen w-64 shrink-0 flex-col bg-primary px-4 py-6">
      <div className="px-2 pb-8">
        <h1 className="text-xl font-semibold text-white">Customs Wiki</h1>
      </div>

      <nav className="flex flex-1 flex-col gap-1">
        {mainItems.map((item) => (
          <NavItem key={item.to} {...item} />
        ))}
      </nav>

      <div className="flex flex-col gap-1 border-t border-white/10 pt-4">
        {bottomItems.map((item) => (
          <NavItem key={item.to} {...item} />
        ))}
      </div>
    </aside>
  );
}
