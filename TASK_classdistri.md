# TASK: Class Distribution Workflow

## Übersicht

Ablauf wenn ein Dozent eine Aufgabe an eine Klasse verteilt ("Share with Class").

---

## Systeme

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│  OpenCloud Web  │────►│ Classes Backend │◄───►│  Reva Backend   │
│  (Extension)    │     │   (Go API)      │     │  (Storage)      │
└─────────────────┘     └─────────────────┘     └─────────────────┘
      UI/Dialog           Orchestrierung          Dateisystem
```

---

## Ablauf

### 1. Dozent wählt Ordner → Rechtsklick → "Share with Class"

### 2. Extension ruft Preview-Endpoint auf

```http
POST /api/v1/classes/preview
{ "resource_path": "/dozent/mathe/Aufgabe_03_Bruchrechnung" }
```

**Response:**
```json
{
  "class_file": "CLASS_4b.md",
  "students": ["max.mustermann", "anna.schmidt", "tom.klein"],
  "student_count": 3,
  "suggested_task_name": "Aufgabe_03_Bruchrechnung"
}
```

### 3. Extension zeigt Dialog

```
┌─────────────────────────────────────────────────┐
│  Aufgabe an Klasse verteilen                    │
├─────────────────────────────────────────────────┤
│                                                 │
│  Klassenliste:  CLASS_4b.md                     │
│                                                 │
│  ▶ 3 Schüler anzeigen                          │
│    ┌─────────────────────────────┐              │
│    │ max.mustermann              │              │
│    │ anna.schmidt                │              │
│    │ tom.klein                   │              │
│    └─────────────────────────────┘              │
│                                                 │
│  Aufgabenname: [Aufgabe_03_Bruchrechnung___]    │
│                 ↑ vorausgefüllt aus Ordnername  │
│                                                 │
│  Gültigkeit:   [▼ 3 Tage_________________ ]     │
│                                                 │
│              [ Abbrechen ]  [ Verteilen ]       │
└─────────────────────────────────────────────────┘
```

**Elemente:**
| Element | Typ | Beschreibung |
|---------|-----|--------------|
| Klassenliste | readonly | Gefundener Dateiname zur Kontrolle |
| Schülerliste | aufklappbar | Kennungen aus der Datei |
| Aufgabenname | Input | **Vorausgefüllt mit Ordnername**, editierbar |
| Gültigkeit | Dropdown | 1 Tag, 3 Tage, 1 Woche, Datum |

### 4. Extension ruft Share-Endpoint auf

```http
POST /api/v1/classes/share
{
  "resource_path": "/dozent/mathe/Aufgabe_03_Bruchrechnung",
  "task_name": "Aufgabe_03_Bruchrechnung",
  "expires_in": "72h"
}
```

---

## Backend-Logik

### Klassenliste finden

**Pattern:** `^(CLASS|CLASS_.*|Klasse_.*)\.md$` (case-insensitive)

| Gefunden | Aktion |
|----------|--------|
| 0 | Fehler 400: "Keine Klassenliste gefunden" |
| 1 | Diese verwenden |
| >1 | Fehler 400: "Mehrere Klassenlisten: [Liste]" |

### Klassenliste parsen

```
# Kommentar (ignoriert)
max.mustermann    # Inline-Kommentar (ignoriert)
anna.schmidt
```

Regeln: `#` abschneiden → trimmen → leere Zeilen skippen

### Pro Schüler

1. Unterordner: `{resource_path}/{student_id}/`
2. Dateien kopieren (ohne CLASS*.md, SHARES.md)
3. Share via Reva erstellen (Schreibrecht, Ablauf)

### Speichern

- `class_distributions`: Distribution-Metadaten + title
- `student_shares`: Pro Schüler Link + expires_at
- `students`: Neu anlegen falls unbekannt (password_hash=NULL)

### SHARES.md schreiben

```
# Shares für: Aufgabe_03_Bruchrechnung
# Gültig bis: 2025-03-09

max.mustermann: https://cloud/s/xK9mZ3
anna.schmidt: https://cloud/s/pL4nQ7
```

---

## API-Endpunkte

| Method | Endpoint | Beschreibung |
|--------|----------|--------------|
| POST | `/api/v1/classes/preview` | Klassenliste validieren, Vorschau |
| POST | `/api/v1/classes/share` | Distribution durchführen |
| GET | `/api/v1/classes/{id}/shares` | Shares abrufen |
| DELETE | `/api/v1/classes/{id}/shares` | Shares widerrufen |

---

## Fehler

| Fehler | HTTP | Meldung |
|--------|------|---------|
| Keine Klassenliste | 400 | "Keine Klassenliste gefunden" |
| Mehrere Klassenlisten | 400 | "Mehrere gefunden: X, Y" |
| Leere Liste | 400 | "Keine Schüler in Liste" |
| Ordner fehlt | 404 | "Ordner nicht gefunden" |

---

## Offene Punkte

- [ ] Reva-API für Share-Erstellung
- [ ] Erneutes "Share with Class" auf selben Ordner?
- [ ] Dozent-Übersicht alter Distributions?
