import { AlertTriangle, Lock, PencilLine } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

// Polled so a colleague starting or ending an editing session shows up
// without a reload. The shared files sync via OneDrive with a delay of
// seconds to minutes, so polling faster would not make this more current.
const POLL_INTERVAL_MS = 15000;

function formatTime(iso) {
  return new Date(iso).toLocaleString("de-CH", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

async function requestJSON(url, method = "GET") {
  const response = await fetch(url, { method });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Bearbeitungsstatus konnte nicht geladen werden.");
  return data;
}

const bannerStyles = {
  info: "border-sky-200 bg-sky-50 text-sky-800",
  warning: "border-amber-200 bg-amber-50 text-amber-800",
  error: "border-red-200 bg-red-50 text-red-700",
};

const buttonStyles = {
  info: "hover:bg-sky-100",
  warning: "hover:bg-amber-100",
  error: "hover:bg-red-100",
};

function Banner({ tone, icon: Icon, children, actions }) {
  return (
    <div className={`flex items-center justify-between gap-4 border-b px-8 py-2 text-xs ${bannerStyles[tone]}`}>
      <span className="flex items-center gap-2">
        {Icon && <Icon size={14} strokeWidth={2} className="shrink-0" />}
        <span>{children}</span>
      </span>
      {actions && <div className="flex shrink-0 gap-1">{actions}</div>}
    </div>
  );
}

function BannerButton({ tone, onClick, disabled, children }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className={`rounded-md px-2 py-1 font-medium transition-colors disabled:opacity-50 ${buttonStyles[tone]}`}
    >
      {children}
    </button>
  );
}

function ConflictBanner({ published, busy, onDiscard, onForce }) {
  function confirmDiscard() {
    const confirmed = window.confirm(
      `Ihre noch nicht veröffentlichten Änderungen werden verworfen und der Stand von ${published.user} ` +
        `(${formatTime(published.publishedAt)}) übernommen.\n\nFortfahren?`,
    );
    if (confirmed) onDiscard();
  }

  function confirmForce() {
    const confirmed = window.confirm(
      `Ihr Stand wird veröffentlicht und ersetzt den Stand von ${published.user} ` +
        `(${formatTime(published.publishedAt)}). Dessen Änderungen gehen dabei verloren.\n\nFortfahren?`,
    );
    if (confirmed) onForce();
  }

  return (
    <Banner
      tone="error"
      icon={AlertTriangle}
      actions={
        <>
          <BannerButton tone="error" onClick={confirmDiscard} disabled={busy}>
            Stand von {published.user} übernehmen
          </BannerButton>
          <BannerButton tone="error" onClick={confirmForce} disabled={busy}>
            Meinen Stand veröffentlichen
          </BannerButton>
        </>
      }
    >
      {published.user} (PC {published.machine}) hat am {formatTime(published.publishedAt)} einen neueren Stand
      veröffentlicht, während hier noch unveröffentlichte Änderungen liegen. Welcher Stand soll gelten?
    </Banner>
  );
}

function HeldByOtherBanner({ holder, busy, onTakeOver }) {
  function confirmTakeOver() {
    const confirmed = window.confirm(
      `Nur im Notfall verwenden.\n\n${holder.user} (PC ${holder.machine}) bearbeitet gerade. ` +
        "Wenn Sie übernehmen, kann diese Person nichts mehr ändern, bis Sie fertig sind. " +
        "Klären Sie das wenn möglich vorher ab.\n\nTrotzdem übernehmen?",
    );
    if (confirmed) onTakeOver();
  }

  return (
    <Banner
      tone="warning"
      icon={Lock}
      actions={
        <BannerButton tone="warning" onClick={confirmTakeOver} disabled={busy}>
          Trotzdem übernehmen
        </BannerButton>
      }
    >
      {holder.user} (PC {holder.machine}) bearbeitet gerade seit {formatTime(holder.acquiredAt)}. Änderungen sind bis
      dahin gesperrt, Suchen funktioniert normal.
    </Banner>
  );
}

function OwnSessionBanner({ publish, busy, onEnd }) {
  const publishState = publish?.lastError
    ? `Veröffentlichen fehlgeschlagen: ${publish.lastError}`
    : publish?.pending
      ? "Änderungen werden in Kürze für alle veröffentlicht."
      : publish?.published
        ? `Alle Änderungen veröffentlicht (${formatTime(publish.published.publishedAt)}).`
        : "";

  return (
    <Banner
      tone={publish?.lastError ? "error" : "info"}
      icon={PencilLine}
      actions={
        <BannerButton tone="info" onClick={onEnd} disabled={busy}>
          Bearbeitung beenden
        </BannerButton>
      }
    >
      Sie bearbeiten gerade, andere können solange nichts ändern. {publishState}
    </Banner>
  );
}

// EditingBanner shows who is editing and whether changes reached everyone:
// a conflict between two published states, a colleague's editing session
// (with emergency takeover), or this machine's own session.
export default function EditingBanner() {
  const [lock, setLock] = useState(null);
  const [publish, setPublish] = useState(null);
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);

  const loadStatus = useCallback(async () => {
    try {
      const [lockStatus, publishStatus] = await Promise.all([
        requestJSON("/api/edit-lock"),
        requestJSON("/api/publish"),
      ]);
      setLock(lockStatus);
      setPublish(publishStatus);
      setError(null);
    } catch (err) {
      setError(err instanceof TypeError ? null : err.message);
    }
  }, []);

  useEffect(() => {
    loadStatus();
    const interval = setInterval(loadStatus, POLL_INTERVAL_MS);
    window.addEventListener("focus", loadStatus);
    return () => {
      clearInterval(interval);
      window.removeEventListener("focus", loadStatus);
    };
  }, [loadStatus]);

  async function runAction(url, method) {
    setBusy(true);
    try {
      await requestJSON(url, method);
      await loadStatus();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }

  if (error) return <Banner tone="error">{error}</Banner>;

  if (publish?.conflict) {
    return (
      <ConflictBanner
        published={publish.published}
        busy={busy}
        onDiscard={() => runAction("/api/publish/discard", "POST")}
        onForce={() => runAction("/api/publish/force", "POST")}
      />
    );
  }

  if (lock?.holder && !lock.mine) {
    return (
      <HeldByOtherBanner
        holder={lock.holder}
        busy={busy}
        onTakeOver={() => runAction("/api/edit-lock/takeover", "POST")}
      />
    );
  }

  if (lock?.mine) {
    return <OwnSessionBanner publish={publish} busy={busy} onEnd={() => runAction("/api/edit-lock", "DELETE")} />;
  }

  return null;
}
