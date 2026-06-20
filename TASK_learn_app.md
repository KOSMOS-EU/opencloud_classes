# TASK: Learn-App Integration in classes

## Kontext

classes verteilt aktuell Aufgaben aus einem **Ordner im persönlichen Space** des Dozenten.
Der Ordner enthält die Dateien + eine `.class`-Datei mit Schülerlisten.

Für den Lernplan-Space (folderviews Learning View) liegen:
- **Inhalte** in einer Lernplan-Hierarchie (Fach → Themenbereich → Thema)
- **Klassenlisten** in `.classes/klasse_YYYY.md` im Space-Root (nicht im Aufgabenordner)
- **Aufgaben** als `.task` JSON-Dateien mit seite.md im Thema-Ordner

## Architektur-Entscheidungen

### Kein Public Link — classes rendert selbst
Das Thema wird **nicht** als OpenCloud Public Link weitergegeben.
Der classes-Dienst liest `seite.md` + `.task`-Dateien direkt aus dem Space
und rendert sie im eigenen Portal (analog Quiz-Renderer).

### Zwei-Stufen-Quittierung
Manche Aufgaben erfordern Lehrer-Bestätigung (`"requiresConfirmation": true` in `.task`).
- Schüler markiert Aufgabe als erledigt → ☑️
- Lehrer bestätigt im Admin-Dashboard → ✅ (mit Name des Lehrers)

### Thema-Bewertung
Schüler können jedes Thema mit Daumen hoch/runter bewerten.
Aggregierte Auswertung im Admin-Dashboard.

## Implementierungsstand

### Phase 1: Klassenliste aus Space ✅ (learn_app-phase1)

| Feature | Datei | Status |
|---------|-------|--------|
| `IsSpaceClassFile()` — `.md` in `.classes/` erkennen | `pkg/reva/storage.go` | ✅ |
| `FindSpaceClassFiles()` — `.classes/` im Space-Root durchsuchen | `pkg/reva/storage.go` | ✅ |
| `ScanFolder()` Fallback auf `.classes/*.md` | `pkg/reva/storage.go` | ✅ |
| `FolderScanResult.ClassFilePath` + `ClassFromSpace` | `pkg/reva/storage.go` | ✅ |
| `Preview()` nutzt `scanResult.ClassFilePath` | `pkg/service/v0/classes.go` | ✅ |
| `ShareWithClass()` nutzt `ScanFolder` statt `FindClassFile` | `pkg/service/v0/classes.go` | ✅ |
| `PreviewResponse.ClassFromSpace` Feld | `pkg/service/v0/classes.go` | ✅ |

### Phase 2: Thema verteilen ✅ (learn_app-phase2)

**Backend — ShareThema Endpoint**:

| Feature | Datei | Status |
|---------|-------|--------|
| `POST /api/v1/classes/share-thema` Endpoint | `service.go` | ✅ |
| `ShareThema()` — speichert storageID:path, kein Public Link | `classes.go` | ✅ |
| `class_distributions.type` Feld ("assignment" / "learn") | `db/sqlite.go` | ✅ |
| Alle DB-Queries lesen/schreiben `type` | `db/sqlite.go` | ✅ |
| `Assignment.Type` + `Assignment.DistributionID` | `db/models.go` | ✅ |

**Backend — Thema-Renderer**:

| Feature | Datei | Status |
|---------|-------|--------|
| `GET /portal/thema/{id}` — Token-basierter Zugang | `thema.go` | ✅ |
| `GET /portal/api/thema/{id}` — Portal-Session-Zugang | `thema.go` | ✅ |
| Liest `seite.md` + `.task`-Dateien aus Space | `thema.go` | ✅ |
| `ThemaContent` JSON-Response (title, description, tasks) | `thema.go` | ✅ |
| `TaskFileData.RequiresConfirmation` Feld | `thema.go` | ✅ |

**Backend — Task-Completion + Ratings**:

| Feature | Datei | Status |
|---------|-------|--------|
| `thema_task_results` Tabelle (is_completed, confirmed_by, confirmed_at) | `db/sqlite.go` | ✅ |
| `thema_ratings` Tabelle (rating: 1/-1) | `db/sqlite.go` | ✅ |
| `POST /portal/api/thema/{id}/task/{filename}/complete` | `thema.go` | ✅ |
| `POST /portal/api/thema/{id}/rate` | `thema.go` | ✅ |
| `GET /portal/api/thema/{id}/status` | `thema.go` | ✅ |
| `POST /portal/admin/api/thema/{id}/confirm/{studentId}/{filename}` | `thema.go` | ✅ |
| `GET /portal/admin/api/thema/{id}/progress` — Fortschrittsmatrix | `thema.go` | ✅ |
| Learn-Assignments: Thema-Launch-Token in Portal-API | `portal.go` | ✅ |

**Web Extension**:

| Feature | Datei | Status |
|---------|-------|--------|
| "Thema verteilen" Action (sichtbar bei `oy.app` Metadata) | `index.ts` | ✅ |
| `ShareThemaModal.vue` — Dialog mit Klasse + Info | `ShareThemaModal.vue` | ✅ |
| `shareThema()` API-Aufruf | `index.ts` | ✅ |
| `PreviewResponse.classFromSpace` Anzeige | `ShareThemaModal.vue` | ✅ |

### Phase 3: Portal Learn-Ansicht ✅ (learn_app-phase3)

| Feature | Datei | Status |
|---------|-------|--------|
| `ThemaView.vue` — Thema-Seite mit Markdown + Tasks | `portal/src/views/ThemaView.vue` | ✅ |
| seite.md Rendering (marked, YAML-Frontmatter-Strip) | `ThemaView.vue` | ✅ |
| Task-Karten mit Checkbox-Toggle (⬜ → ☑️ → ✅) | `ThemaView.vue` | ✅ |
| Task-Typ-Badges, Dauer, Sozialform, Anhänge | `ThemaView.vue` | ✅ |
| requiresConfirmation Hinweis + Lehrer-Name | `ThemaView.vue` | ✅ |
| Fortschrittsbalken (X / Y erledigt) | `ThemaView.vue` | ✅ |
| Daumen hoch/runter Rating im Header | `ThemaView.vue` | ✅ |
| AssignmentCard: 📖-Icon + grünes "Thema"-Badge | `AssignmentCard.vue` | ✅ |
| AssignmentCard: "Thema öffnen" Button (router-link) | `AssignmentCard.vue` | ✅ |
| Router: `/portal/thema/:distributionId` | `main.ts` | ✅ |
| `marked` Dependency | `package.json` | ✅ |

## Ablauf "Thema verteilen"

```
1. Lehrkraft klickt auf Thema-Ordner → Drei-Punkte → "Thema verteilen"
2. Web Extension: POST /preview an classes API
   - classes sucht .class im Ordner → nicht gefunden
   - Fallback: sucht .classes/*.md im Space-Root → findet klasse_2024.md
   - Rückgabe: { classFile, classFromSpace, students, suggestedTaskName }
3. ShareThemaModal zeigt: "Thema X an Klasse Y verteilen (25 Schüler)"
4. Lehrkraft bestätigt
5. Web Extension: POST /share-thema an classes API
   - classes speichert storageID:path als SourceResourceID
   - Für jeden Schüler: Share-Record mit Verweis auf Distribution
   - KEIN Public Link — classes rendert Thema selbst
6. Schüler sieht im Portal: Learn-Aufgabe mit "Thema öffnen" Button
7. Klick → ThemaView: seite.md + Task-Karten + Checkboxen
8. Schüler quittiert Aufgaben, bewertet Thema
9. Lehrer sieht Fortschritt im Admin-Dashboard
```

## API-Übersicht

### Teacher API (OIDC-Auth via Web Extension)
| Method | Endpoint | Beschreibung |
|--------|----------|-------------|
| POST | `/api/v1/classes/preview` | Ordner scannen, Klasse + Quizzes finden |
| POST | `/api/v1/classes/share` | Aufgabe an Klasse verteilen (type: assignment) |
| POST | `/api/v1/classes/share-thema` | Thema an Klasse verteilen (type: learn) |

### Student Portal API (JWT-Auth)
| Method | Endpoint | Beschreibung |
|--------|----------|-------------|
| GET | `/portal/api/assignments` | Alle Aufgaben (assignment + learn) |
| GET | `/portal/api/thema/{id}` | Thema-Inhalt (seite.md + tasks) |
| GET | `/portal/api/thema/{id}/status` | Eigener Fortschritt + Rating |
| POST | `/portal/api/thema/{id}/task/{filename}/complete` | Aufgabe quittieren |
| POST | `/portal/api/thema/{id}/rate` | Thema bewerten (1/-1) |

### Admin API (OIDC-Session)
| Method | Endpoint | Beschreibung |
|--------|----------|-------------|
| GET | `/portal/admin/api/thema/{id}/progress` | Fortschrittsmatrix |
| POST | `/portal/admin/api/thema/{id}/confirm/{studentId}/{filename}` | Aufgabe bestätigen |

## DB-Schema (neue Tabellen/Felder)

```sql
-- Feld in class_distributions
ALTER TABLE class_distributions ADD COLUMN type TEXT DEFAULT 'assignment';

-- Aufgaben-Quittierung
CREATE TABLE thema_task_results (
    distribution_id, student_id, task_filename,
    is_completed, completed_at,
    confirmed_by, confirmed_at,   -- Lehrer-Bestätigung
    UNIQUE(distribution_id, student_id, task_filename)
);

-- Thema-Bewertung
CREATE TABLE thema_ratings (
    distribution_id, student_id,
    rating INTEGER,  -- 1 = 👍, -1 = 👎
    UNIQUE(distribution_id, student_id)
);
```

## Offene Punkte / Nächste Schritte

- [ ] Admin-Dashboard UI für Thema-Fortschritt (Heatmap wie bei Quizzes)
- [ ] Mehrere Themen gleichzeitig verteilen (Batch)
- [ ] `.task` Datei: `requiresConfirmation` in Beispiel-Content einbauen
- [ ] Attachment-Download im ThemaView (aktuell nur Name angezeigt)
- [ ] Thema-Lösung anzeigen nach Bearbeitung (Selbstkorrektur)
- [ ] OIDC Federation mit Schullogin (Sachsen)
