# Übergabe · 0B.2 offline abgeschlossen, 0B.3 vorbereitet

**12.12.2026 · STOP vor authentifizierten Provider-Aufrufen.** Phase 0A ist in 9e869ff und [0B.1](docs/poc/PHASE_0B1_RESULTS.md) in e8ebd0b lokal gesichert. Für weitere Arbeit ausschließlich die [neuen Befehle und Abnahmekriterien](docs/poc/PHASE_0B2_RESULTS.md) verwenden.

- SDK 1.0.62 und native CLI 1.1.111 im abgeschotteten Linux-AMD64-Container gestartet. Fünf native Starts, Median 386 ms bis ready, 179–269 MiB Container-Peak ohne Inferenz. Keine bestehenden Sitzungen. QEMU ohne AVX startete die CLI. J4125 und DS423+ ungetestet.
- Instrumentierte Daemons endeten nach rund vier Sekunden per SIGKILL. SDK-Queries mit dontAsk werden abgewiesen. Kein Graceful-Shutdown- oder Toolfreiheitsnachweis. Keine Produktionsfreigabe.
- [Qoder-Einzelprobe](poc/qoder-once.mjs) trennt SDK-Katalog und Usage von einer direkten CLI-Inferenz. Zuerst Risikoentscheidung zum Katalog. Nur bei bestätigter ID MiMo V2.6 Pro für einen separaten Versuch. 20 vorhandene Credits sind ein Ziel ohne garantierten Stopp. 0 USD Zusatzkosten vorausgesetzt. Ohne ausdrückliche Risikoannahme und geklärte Nutzungsrechte gesperrt.
- [OpenRouter](poc/probe.mjs) unabhängig mit GPT-4.1 Nano über Azure und ZDR. Vorschlag ein POST, eigener unbenutzter Schlüssel mit 0,08 USD Limit innerhalb des 0,25-USD-Rahmens. Kein Retry und kein Fallback.
- Beide Pfade brauchen separat freigegebene isolierte Testnetze und manuelle Zugangseingabe. Keine Zugangsdaten an Agenten übermitteln. Keine Live-Anfrage bis zur jeweiligen Freigabe. Kein Worker-Core, keine NAS-Arbeiten oder externe Veröffentlichung.

[Messskript](poc/runtime.mjs) · [Testimage](poc/Qoder.Dockerfile) · [Emulation](poc/Legacy.Dockerfile) · [Produktionsvorgaben](DEPLOYMENT.md).
