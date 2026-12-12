# Annahmen und offene Entscheidungen

Die folgenden praktischen Nachweise sind offen. [Bewertung des Reviews](reviews/PHASE_0A_REVIEW_RESOLUTION.md). Keine Account-, Hardware- oder Produktionsprüfung in 0A.

| Zeitpunkt und Verantwortlicher | Zu klären | Bis dahin |
| --- | --- | --- |
| Vor Live-PoC · Betreiber | Ist die Weitergabe eigener Aufgaben über einen dauerhaften MCP-Dienst mit Lite und PAT erlaubt? Gelten Automationslimits, ist ein Organisationskonto erforderlich und darf die CLI ins private Image? | Qoder offline halten |
| 0B · Betreiber und Astra | Nutzerannahmen zu 4,90 USD im ersten Monat, rund 4.000 Credits inklusive Check-ins, MiniMax M4 0,16× und MiMo V2.6 Pro 0,10× sowie weiteren IDs, Ablauf und Abzugsreihenfolge prüfen. Gibt es nachweislich keine Overages? | Keine Preis- oder Modellvorgaben im Core |
| 0B · Astra | Ist ohne Inferenz ein frischer Katalog verfügbar? Sind tatsächliche Modell-ID, Nebenaufrufe, Restquote, harte Kostenobergrenze und Abbruch verifizierbar? | Unsichere Route sperren |
| 0B · Astra und unabhängige Prüfung | Genügen SDK-Toolverbot und OS-Isolation unter DSM? Funktionieren CLI, libc, SDK und flüchtiges HOME im AMD64-Image? | Nur unabhängigen OpenRouter-Pfad prüfen |
| 0B · Betreiber | Welche OpenRouter-Ziele, Budgets, Schlüsselgrenzen und Datenschutzbedingungen sind erlaubt? Ist ein minimaler Billing-Lesezugang verfügbar? | Keine Cloud-Nutzung ohne Nachweis |
| 0B.1 bis v0.0.1 · Astra | Codex-Stub mit TLS, Bearer und Reconnect, SDK- und Protokollversion, SQLite-Treiber, Schema, Fristen, Tokenberechnung und Testidentitäten festlegen | Versionsmatrix und Offline-Tests vorbereiten |
| Vor v0.1 · Betreiber | Repository-Sichtbarkeit, NAS-Pfad, freier Port, Engine-/Compose-Version, DNS, Zertifikate, OAuth-Aussteller, Scopes und Erreichbarkeit aus allen drei Clients bestätigen | Keine produktiven Änderungen |
| Vor v0.1 · Betreiber und Astra | RAM-Reserve, Wartungsfenster, Aufbewahrung, Backupziel, erlaubter Datenverlust und Wiederanlaufzeit festlegen. Ist Premium-Quota isoliert messbar? | Ressourcen und Sparziele als Hypothesen behandeln |

Vor 0B.2 und 0B.3 je Pfad klären, wie die vorgeschlagenen [Kostenlimits](poc/PROVIDER.md) einschließlich Nebenaufrufen technisch abgesichert werden. Unbekannte Gesamtbelastung schließt Live-Tests aus. Vor der Hauptmessung Quota-Auflösung, unabhängige Prüfer und repräsentativen Aufgabenmix festlegen.

Bei fehlender Qualifikation beider Anbieter Live-Entwicklung anhalten und Ursachen reviewen. Keine automatische Ausweitung von Rechten oder Kosten.
