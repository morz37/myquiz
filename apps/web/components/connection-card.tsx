"use client";

import { useState } from "react";
import { useConnection, useNetwork } from "@/lib/server";
import { desktop } from "@/lib/desktop";

// ConnectionCard shows how players reach this host and the offline (mode C)
// setup: enable macOS Internet Sharing when there is no shared Wi-Fi.
export function ConnectionCard() {
  const { data: conn } = useConnection();
  const { data: net } = useNetwork();
  const [copied, setCopied] = useState(false);

  const lanUrl = conn?.origins?.[0] ?? "";
  const mdnsUrl = conn?.origins?.[1] ?? "";
  const https = net?.https ?? false;

  async function copy() {
    if (!lanUrl) return;
    try {
      await navigator.clipboard.writeText(lanUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard may be unavailable */
    }
  }

  function openSharing() {
    const bridge = desktop();
    if (bridge) void bridge.openSettings("sharing");
    else window.open("x-apple.systempreferences:com.apple.Sharing-Settings.extension");
  }

  return (
    <div className="glass flex flex-col gap-3 p-5">
      <h2 className="text-sm font-semibold text-white/80">Подключение игроков</h2>

      {lanUrl ? (
        <div className="flex flex-wrap items-center gap-2">
          <code className="truncate rounded-lg border border-white/10 bg-black/30 px-3 py-1.5 text-sm text-white/85">
            {lanUrl}
          </code>
          <button
            type="button"
            onClick={copy}
            className="rounded-lg border border-white/15 px-3 py-1.5 text-xs text-white/85 transition hover:bg-white/5"
          >
            {copied ? "Скопировано" : "Копировать"}
          </button>
        </div>
      ) : (
        <p className="text-sm text-white/50">Определяю локальный адрес…</p>
      )}

      {mdnsUrl && (
        <p className="text-xs text-white/45">
          На iPhone/iPad/Mac также работает <span className="text-white/70">{mdnsUrl}</span>
        </p>
      )}

      <p className="text-xs text-white/45">
        {net?.sharing_active
          ? "Режим офлайн-раздачи включён: игроки подключаются к Wi-Fi с этого Mac."
          : "Режим A: игроки подключаются к той же Wi-Fi сети, что и этот Mac."}
      </p>

      <div className="rounded-xl border border-white/10 bg-white/5 p-3">
        <p className="text-xs font-semibold text-white/75">
          Нет общей Wi-Fi? Раздайте сеть с этого Mac
        </p>
        <p className="mt-1 text-xs text-white/50">
          Включите «Общий доступ к интернету»: источник — проводной/Ethernet или iPhone (USB),
          «для компьютеров, использующих» — Wi-Fi. Mac создаст точку доступа, игроки подключатся
          к ней и сохранят интернет (через NAT). Нужны права администратора.
        </p>
        <p className="mt-1 text-xs text-white/40">
          Если интернета нет совсем: у macOS «Общий доступ» требует источник — проще раздать сеть
          с телефона (хотспот), тогда Mac и игроки подключаются к нему.
        </p>
        <button
          type="button"
          onClick={openSharing}
          className="mt-2 rounded-lg border border-white/15 px-3 py-1.5 text-xs text-white/85 transition hover:bg-white/10"
        >
          Открыть настройки «Общий доступ»
        </button>
      </div>

      {https ? (
        <p className="text-xs text-white/45">
          Камера игроков работает по HTTPS. Перед игрой игроки устанавливают сертификат:{" "}
          <a className="underline" href="/ca.crt">
            ca.crt
          </a>
        </p>
      ) : (
        <p className="text-xs text-amber-300/80">
          HTTPS выключен: камера (селфи) у игроков на телефонах будет недоступна.
        </p>
      )}
    </div>
  );
}
