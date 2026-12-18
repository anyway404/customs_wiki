import { useState } from "react";
import { Outlet } from "react-router-dom";
import EditLockBanner from "./EditLockBanner";
import Sidebar from "./Sidebar";
import StatusBar from "./StatusBar";
import TopBar from "./TopBar";

export default function MainLayout() {
  const [searchQuery, setSearchQuery] = useState("");

  return (
    <div className="flex h-screen bg-surface">
      <Sidebar />
      <div className="flex flex-1 flex-col overflow-hidden">
        <TopBar value={searchQuery} onChange={setSearchQuery} />
        <EditLockBanner />
        <main className="flex-1 overflow-y-auto">
          <Outlet context={{ searchQuery, setSearchQuery }} />
        </main>
        <StatusBar />
      </div>
    </div>
  );
}
