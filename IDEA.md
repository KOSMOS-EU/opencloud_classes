# CLASSES
## Aufgaben-Publish- und Einreichesystem für OpenCloud

*Technisches Konzept | Version 0.2 | 2025*

---

## 1. Überblick

CLASSES ist ein Erweiterungsmodul für OpenCloud (Fork von ownCloud Infinity Scale / oCIS). Es ermöglicht Dozenten, Aufgaben per Mausklick an eine Klasse zu verteilen, ohne manuelle Link-Verwaltung. Schüler erhalten über ein zentrales Portal eine persönliche Aufgabenliste.

---

## 2. Beteiligte Komponenten

| Komponente | Rolle | Technologie |
|---|---|---|
| OpenCloud | Datei-Ablage, Share-Erzeugung | OpenCloud (oCIS-Fork) |
| CLASSES Extension | Context-Menü, Orchestrierung | OpenCloud Web Plugin |
| Classes API | Microservice, Empfang der Share-Meldungen | REST API (z.B. Go / Node) |
| Classes Portal | Schüler-Aufgabenliste, Login | Web-Frontend + DB |
| CLASS_*.md / Klasse_*.md | Klassenliste (Pflege durch Dozent) | Markdown-Datei im Ordner |

---

## 3. Datenstruktur im Dozenten-Ordner

Der Dozent legt einen Ordner in OpenCloud an. Dieser enthält:

- Die Aufgaben-Dateien (beliebig)
- Eine oder mehrere Klassenlisten-Dateien nach dem unten beschriebenen Namensschema

### 3.1 Dateiname-Konvention

Das Modul erkennt Klassenlisten-Dateien anhand eines Präfix-Musters. Beide Schreibweisen sind gleichwertig gültig:

| Präfix | Sprache | Beispiele |
|---|---|---|
| `CLASS_` | Englisch | `CLASS_4b.md` · `CLASS_LK-Mathe.md` · `CLASS_2024-Physik.md` |
| `Klasse_` | Deutsch | `Klasse_4b.md` · `Klasse_94B.md` · `Klasse_Informatik-G1.md` |

Der Teil nach dem Unterstrich ist frei wählbar (Jahrgang, Kursbezeichnung, Schuljahr). Ein Ordner kann mehrere Klassenlisten enthalten; beim Verteilen wählt der Dozent welche verwendet werden soll.

### 3.2 Dateiinhalt & Kommentare

Jede Zeile enthält genau eine Schülerkennung. Kommentare werden mit `#` eingeleitet – alles ab dem `#` wird beim Einlesen ignoriert. So können Vermerke direkt in der Datei gepflegt werden, ohne den Prozess zu beeinflussen.

**Beispiel `Klasse_4b.md`:**

```
# Klasse 4b – Schuljahr 2024/25
# Stand: September 2024

max.mustermann    # neu seit Oktober
anna.schmidt
tom.klein         # Wiederholer
# sara.bauer      # ausgeschieden – Zeile deaktiviert
```

**Parsing-Regel:**

| Schritt | Aktion |
|---|---|
| 1 | Zeile einlesen |
| 2 | `#` und alles danach abschneiden |
| 3 | Whitespace trimmen |
| 4 | Leere Zeile → überspringen |
| 5 | Rest = Kennung → in Liste aufnehmen |

Die Klassenliste bleibt über Jahre stabil. Schüler behalten ihre Kennung über die gesamte Schulzeit. Wechselt eine Klasse von Jahrgang 4 zu 5, bleibt die Datei nahezu unverändert – nur bei Zu- oder Abgängen wird eine Zeile ergänzt, entfernt oder auskommentiert.

---

## 4. Ablauf: „Share with Class"

Der Dozent klickt im OpenCloud-Context-Menü auf „Share with Class". Das CLASSES-Modul führt dann automatisiert folgende Schritte aus:

| Schritt | Aktion |
|---|---|
| 1 | Klassenlisten-Dateien im Ordner erkennen → Dozent wählt eine aus |
| 2 | Datei einlesen → Liste der Schülerkennungen parsen |
| 3 | Für jeden Schüler: Ordner duplizieren (ohne Klassenlisten-Datei) |
| 4 | Für jeden duplizierten Ordner: Share-Link in OpenCloud erzeugen (Ablauf: 1 Tag) |
| 5 | Für jeden erzeugten Link: `POST /api/share` an Classes API senden |
| 6 | Classes API speichert den Link in der Portal-Datenbank |
| 7 | Schüler sieht den Link sofort in seinem Portal-Dashboard |

---

## 5. Classes API – Schnittstelle

Das CLASSES-Modul kommuniziert mit der Classes API über einen einzigen Endpoint. Die API ist der einzige Schreiber; das Portal ist read-only für Schüler.

### POST /api/share – Link einmelden

```http
POST /api/share
Authorization: Bearer <service-token>

{
  "student_id": "max.mustermann",
  "url":        "https://cloud.schule.de/s/xK9mZ3",
  "task":       "Aufgabe_03_Mathe",
  "expires":    "2024-12-21T23:59:59Z"
}
```

### GET /api/shares?student_id=max.mustermann – Aufgabenliste abrufen

```json
[{
  "task":    "Aufgabe_03_Mathe",
  "url":     "https://cloud.schule.de/s/xK9mZ3",
  "expires": "2024-12-21T23:59:59Z"
}]
```

Die Authentifizierung zwischen CLASSES-Modul und API erfolgt per Service-Token. Dieser Token wird im Modul konfiguriert und ist nicht öffentlich.

---

## 6. Classes Portal – Schüler-Zugang

Das Portal ist eine schlanke Web-Applikation. Schüler melden sich mit ihrer Kennung und einem Passwort an und sehen ausschließlich ihre eigenen aktuellen Links.

### Warum kein Passwort auf den Share-Links?

OpenCloud erzeugt Share-Links mit kryptischen Hash-Bestandteilen (z.B. `/s/xK9mZ3p8Lq...`). Da nur der betreffende Schüler diesen Link über das Portal sieht, ist ein zusätzliches Link-Passwort redundant – es würde nur Reibung erzeugen ohne Sicherheitsgewinn. Der Zugangsschutz liegt im Portal-Login.

### 6.1 Nutzerverwaltung

Die Kennung ist das Konto. Es gibt kein separates Konto-Anlegen – ein Konto existiert implizit, sobald eine Kennung bekannt ist. Der einzige Verwaltungsvorgang ist das Setzen oder Überschreiben eines Passworts.

**Automatische Anlage beim Share-Eingang**

Meldet das CLASSES-Modul einen Link für eine dem Portal noch unbekannte Kennung, wird das Konto automatisch angelegt – jedoch ohne Passwort. Der Schüler kann sich erst einloggen, nachdem ein Admin ein Passwort gesetzt hat. Es geht kein Link verloren; der Prozess wird nicht blockiert.

**Admin-Interface**

Das Admin-Interface benötigt genau eine Funktion: Kennung eingeben, Passwort setzen oder überschreiben, speichern. Damit lassen sich sowohl initiale Zugänge einrichten als auch vergessene Passwörter zurücksetzen.

**Kein Self-Service Passwort-Reset**

Ein Self-Service-Reset würde eine hinterlegte E-Mail-Adresse erfordern. Damit entstünde ein weiteres personenbezogenes Datum – was im Schulkontext aus Datenschutzgründen vermieden werden soll. Der Reset erfolgt ausschließlich durch den Admin.

### 6.2 Datenschutz & Datensparsamkeit

- Kennung idealerweise pseudonymisiert (z.B. `mmu2019` statt `max.mustermann`) – dann kein direkt personenbezogenes Datum
- Keine E-Mail-Adressen, keine Klarnamen, keine weiteren Profilfelder
- Passwörter werden ausschließlich als Hash gespeichert (bcrypt)
- Share-Links enthalten keine personenbezogenen Informationen – nur kryptische Hash-Token

### 6.3 Datenbankschema

**Tabelle: users**

| Feld | Typ | Beschreibung |
|---|---|---|
| id | INTEGER PK | Primärschlüssel |
| student_id | TEXT UNIQUE | Pseudonymisierte Kennung (identisch mit Klassenliste) |
| password_hash | TEXT | bcrypt-Hash; NULL = Konto gesperrt, kein Login möglich |
| created_at | DATETIME | Zeitstempel der ersten Erwähnung |

**Tabelle: shares**

| Feld | Typ | Beschreibung |
|---|---|---|
| id | INTEGER PK | Primärschlüssel |
| student_id | TEXT FK | Referenz auf users.student_id |
| task | TEXT | Aufgabenname (Ordnername) |
| url | TEXT | OpenCloud Share-Link (Hash-URL) |
| expires_at | DATETIME | Ablaufdatum des Links |
| created_at | DATETIME | Zeitstempel der Einmeldung |

---

## 7. Architektur-Übersicht

```
OpenCloud (Fork oCIS)
  └── CLASSES Web Extension
        ├── Context-Menu: "Share with Class"
        ├── erkennt CLASS_*.md / Klasse_*.md
        ├── parst Kennungen (# = Kommentar)
        ├── ruft OpenCloud Share-API auf (je Schüler)
        └── POST /api/share  →  Classes API

Classes API  (Microservice)
  ├── POST /api/share        ← nur Modul darf schreiben (Service-Token)
  ├── GET  /api/shares       ← Portal liest Schüler-Links
  └── Portal-Datenbank  (SQLite oder Postgres)

Classes Portal  (Web-Frontend)
  ├── Login: Kennung + Passwort
  ├── Dashboard: Liste aktueller Aufgaben-Links des Schülers
  └── Admin: Passwort setzen / überschreiben
```

---

## 8. Offene Punkte / Nächste Schritte

- Prüfen: Welche Share-APIs sind im OpenCloud-Fork tatsächlich verfügbar? (kritischer Pfad)
- Verhalten bei wiederholtem „Share with Class" auf demselben Ordner: überschreiben, neue Version, oder blockieren?
- Optional: redeemed-Flag – sieht der Dozent, welche Schüler ihren Link bereits geöffnet haben?
- Ablauf-Strategie: Links nach Ablauf aus Portal ausblenden oder archivieren?

---

*Stand: 2025 | NU Technologies Leipzig | Entwurf zur internen Abstimmung*

