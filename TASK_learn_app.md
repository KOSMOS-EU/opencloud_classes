# TASK: Learn-App Integration in classes

## Kontext

classes verteilt aktuell Aufgaben aus einem **Ordner im persönlichen Space** des Dozenten.
Der Ordner enthält die Dateien + eine `.class`-Datei mit Schülerlisten.

Für den Lernplan-Space (folderviews Learning View) liegen:
- **Inhalte** in einer Lernplan-Hierarchie (Fach → Themenbereich → Thema)
- **Klassenlisten** in `.classes/klasse_YYYY.md` im Space-Root (nicht im Aufgabenordner)
- **Aufgaben** als `.task` JSON-Dateien mit seite.md im Thema-Ordner

## Was sich ändern muss

### 1. Klassenliste auch aus dem Space lesen (nicht nur aus dem Ordner)

**Aktuell**: `ScanFolder()` sucht `.class`-Datei im selben Ordner wie die Aufgabe.
**Neu**: Wenn im Ordner keine `.class`-Datei gefunden wird, suche im **Space-Root**
unter `.classes/` nach `*.md`-Dateien (Fallback).

```
Ordner hat .class → verwende wie bisher
Ordner hat keine .class → suche ../../.classes/*.md (Space-Root)
  → mehrere .md gefunden → Dozent wählt im Dialog
  → eine .md → verwende diese
  → keine → Fehler wie bisher
```

**Betroffene Dateien**:
- `pkg/reva/storage.go` → `ScanFolder()` / `FindClassFile()` erweitern
- `pkg/service/v0/classes.go` → `Preview()` Fallback-Logik
- Format-Kompatibilität: `.class` (zeilenbasiert) und `.md` (gleiche Syntax) sind identisch im Parsing

### 2. Neuer Button "Thema verteilen" in der Web Extension

**Aktuell**: Nur "Verteile an Klasse" Button für beliebige Ordner.
**Neu**: Zusätzlicher Button "Thema verteilen" der für `_type_thema` Ordner
(erkennbar an `oy.app` Metadata) erscheint.

**Unterschied zu "Verteile an Klasse"**:
- "Verteile an Klasse" → kopiert Ordner pro Schüler (bestehend)
- "Thema verteilen" → erzeugt **einen Public Link** auf den Thema-Ordner
  und meldet diesen an classes API → alle Schüler sehen denselben Link

**Warum ein Link statt Kopie?**
Lern-Themen sind **Read-Only** für Schüler — sie sollen die Aufgaben
lesen/anschauen, nicht bearbeiten. Kein Upload, keine Schüler-Kopie nötig.
Ein einziger Freigabelink pro Thema reicht.

**Mehrere Themen gleichzeitig?**
Werden mehrere Themen ausgewählt → je Thema ein Freigabelink → je Link
ein POST an classes API → jeder Schüler sieht alle Themen als separate Aufgaben.

### 3. Classes API: Neuer Typ "learn"

**Aktuell**: `POST /api/share` meldet `{ student_id, url, task, expires }`.
**Neu**: Zusätzliches Feld `type: "learn"` (vs. `type: "assignment"` bestehend).

```json
POST /api/share
{
  "student_id": "anna.schmidt",
  "url": "https://cloud.schule.de/s/xK9mZ3",
  "task": "Haupt- und Nebensätze",
  "type": "learn",
  "expires": "2025-07-31T23:59:59Z"
}
```

Im Portal werden learn-Aufgaben visuell anders dargestellt:
- Icon: Buch statt Ordner
- Klick öffnet den Freigabelink (Read-Only Ansicht des Themas)
- Kein "Abgabe"-Button (Read-Only)

### 4. Portal: Learn-Aufgaben rendern

**Aktuell**: Portal zeigt Link + Aufgabenname.
**Neu**: Für `type: "learn"` den Freigabelink einbetten oder als Karte anzeigen.

**Option A** (einfach): Nur Link anzeigen, Schüler klickt → OpenCloud Public Link View.
**Option B** (nice): classes-Dienst liest `.task` + `seite.md` per WebDAV und rendert als Karten.

Für Phase 1 reicht Option A.

## Betroffene Komponenten

| Komponente | Datei/Pfad | Änderung |
|------------|-----------|----------|
| classes Backend | `pkg/reva/storage.go` | `FindClassFile` Fallback auf `.classes/` |
| classes Backend | `pkg/reva/storage.go` | `.md` als gültiges Klassenlisten-Format |
| classes Backend | `pkg/service/v0/classes.go` | `Preview()` Fallback + Space-Root-Suche |
| classes Backend | `pkg/service/v0/classes.go` | Neuer Endpoint oder erweiterter `Share()` für learn-Typ |
| classes Backend | DB Schema | `shares.type` Feld (TEXT, default "assignment") |
| Web Extension | `src/index.ts` | Neuer Action "Thema verteilen" für Leaf-Ordner |
| Web Extension | `src/components/ShareThemaModal.vue` | Dialog für Thema-Verteilung |
| Portal | `templates/dashboard.html` | Learn-Karten anders rendern |
| Portal | `portal/handlers.go` | Learn-Typ filtern/anzeigen |

## Ablauf "Thema verteilen"

```
1. Lehrkraft klickt auf Thema-Ordner → Drei-Punkte → "Thema verteilen"
2. Web Extension: POST /preview an classes API
   - classes sucht .class im Ordner → nicht gefunden
   - Fallback: sucht .classes/*.md im Space-Root → findet klasse_2024.md
   - Rückgabe: { classFile, students, suggestedTaskName }
3. Dialog zeigt: "Thema X an Klasse Y verteilen (25 Schüler)"
4. Lehrkraft bestätigt
5. Web Extension: Erzeugt Public Link auf den Thema-Ordner
   (OpenCloud Share API: POST /api/v0/shares mit type=public_link)
6. Web Extension: POST /share an classes API
   - Für jeden Schüler: { student_id, url: publicLink, task: themaName, type: "learn" }
7. Classes API speichert in DB
8. Schüler sieht im Portal: neue Learn-Aufgabe mit Link
```

## Implementierungsreihenfolge

### Phase 1: Klassenliste aus Space
- [ ] `IsClassFile()` erweitern: auch `.md` akzeptieren wenn Präfix `klasse_` oder in `.classes/`
- [ ] `ScanFolder()` Fallback: bei keiner `.class` im Ordner → Space-Root `.classes/` durchsuchen
- [ ] `Preview()` Fallback-Logik + Space-Root-Pfad berechnen
- [ ] Testen mit bestehendem "Verteile an Klasse" Button auf Lernplan-Space

### Phase 2: Thema verteilen
- [ ] Web Extension: Neue Action "Thema verteilen" (`isVisible` prüft `oy.app` extraProp)
- [ ] ShareThemaModal.vue: Zeigt Klasse + Thema-Info
- [ ] Public Link erzeugen per OpenCloud Share API
- [ ] `POST /share` mit `type: "learn"` an classes API
- [ ] DB Migration: `shares.type` Feld hinzufügen

### Phase 3: Portal Learn-Ansicht
- [ ] Portal Template: Learn-Karten mit Buch-Icon
- [ ] Klick auf Learn-Aufgabe → Freigabelink öffnen
- [ ] Optional: .task Dateien per WebDAV lesen und als Aufgaben-Kacheln rendern
