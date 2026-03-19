# TASKS: Quiz-Extension Implementierung

## Phase 2a: Markdown-Parser

- [x] **T1** `quiz_parser.go` - Grundstruktur
  - [x] T1.1 `ParseQuizMarkdown()` Funktion
  - [x] T1.2 Titel extrahieren (`# Name`)
  - [x] T1.3 Metadaten parsen (`**Key:** Value`)
  - [x] T1.4 Header/Fragen splitten (`---`)
  - [x] T1.5 Fragen parsen (`## Frage N`)
  - [x] T1.6 Optionen parsen (`- Text`, `- Text *`)
  - [x] T1.7 Freitext-Lösung parsen (`> Text`)
  - [x] T1.8 Quiz-Typ auto-erkennen

- [x] **T2** `quiz_parser.go` - Robustheit
  - [x] T2.1 Case-insensitive Metadaten
  - [x] T2.2 Whitespace-Toleranz
  - [x] T2.3 Alternative Frage-Syntax (`## 1.`, `## Aufgabe 1`)
  - [x] T2.4 Fehlende Metadaten mit Defaults füllen
  - [x] T2.5 Validierung (mind. 1 Frage, MC hat richtige Antwort)

- [x] **T3** `quiz_parser_test.go` - Tests
  - [x] T3.1 Testdateien in `testdata/quizzes/` anlegen
  - [x] T3.2 Valid-Tests (complete, minimal, multitype)
  - [x] T3.3 Edge-Case-Tests (whitespace, case, alt-syntax)
  - [x] T3.4 Invalid-Tests (no-questions, no-correct, malformed)

## Phase 2b: Web-Extension (Deployer)

- [x] **T4** `quiz-parser.ts` - TypeScript-Parser (in web-extensions/packages/web-app-classes)
  - [x] T4.1 Interface `QuizDefinition` definieren
  - [x] T4.2 `parseQuizMarkdown()` implementieren
  - [x] T4.3 Tests mit Vitest (quiz-parser.spec.ts)

- [x] **T5** `useClassDistribution.ts` - Share-Integration
  - [x] T5.1 `.quiz` Dateien erkennen (findQuizFiles)
  - [x] T5.2 `<typ>.quizx` Renderer laden (MUSS vorhanden sein)
  - [x] T5.3 Fehler wenn Renderer fehlt
  - [x] T5.4 SHA256 Hash berechnen (calculateHash)
  - [x] T5.5 Quiz-Daten an Share-Request anhängen

## Phase 2c: Datenbank

- [x] **T6** `sqlite.go` - Schema
  - [x] T6.1 `quizzes` Tabelle erstellen
  - [ ] T6.2 `quiz_results` anpassen (quiz_id statt quiz_activity_id) - DEFERRED: QuizActivity bleibt parallel
  - [x] T6.3 Migration schreiben (CREATE TABLE IF NOT EXISTS)
  - [ ] T6.4 `quiz_activities` Tabelle entfernen - DEFERRED: Koexistenz für Übergang

- [x] **T7** `models.go` - Structs
  - [x] T7.1 `Quiz` struct (neu, neben QuizActivity)
  - [ ] T7.2 `QuizResult` struct anpassen - DEFERRED: nutzt weiterhin quiz_activity_id

- [x] **T8** `sqlite.go` - CRUD
  - [x] T8.1 `CreateQuiz()`
  - [x] T8.2 `GetQuiz()`
  - [x] T8.3 `GetQuizzesByDistribution()`
  - [x] T8.4 `ListAllQuizzes()` (Admin)
  - [x] T8.5 `DeleteQuiz()`
  - [x] T8.6 `DeleteQuizzesByDistribution()`
  - [x] T8.7 Store interface aktualisiert

## Phase 2d: Server-Endpoints

- [x] **T9** `classes.go` - Share-Handler
  - [x] T9.1 Quiz-Daten aus Request extrahieren (QuizInput erweitert)
  - [x] T9.2 Quiz in DB speichern (createQuizzes Funktion)
  - [x] T9.3 `.quiz` und `.quizx` von CopyFolderContents ausschließen (in T11)

- [x] **T10** `quiz.go` - Quiz-Endpoints (v2 Architektur)
  - [x] T10.1 `GET /portal/quiz/v2/{quizId}` - Renderer-HTML aus DB + Variablen-Injection
  - [x] T10.2 Variablen ersetzen: `{{QUIZ_DATA}}`, `{{QUIZ_ID}}`, `{{STUDENT_ID}}`, `{{SUBMIT_URL}}`, `{{TOKEN}}`
  - [x] T10.3 `GET /portal/static/quiz.js` - QuizRunner JS ausliefern
  - [x] T10.4 `GET /portal/static/quiz.css` - Quiz-Styling ausliefern
  - [x] T10.5 `POST /portal/quiz/v2/{quizId}/submit` - Antworten speichern
  - [x] T10.6 Score serverseitig berechnen (CalculateScore aus quiz_parser.go)
  - [x] T10.7 Mehrfach-Submit Logik (AttemptCount wird inkrementiert)

- [x] **T11** `storage.go` - Filter
  - [x] T11.1 `IsQuizFile()` Funktion (`.quiz`)
  - [x] T11.2 `IsQuizRendererFile()` Funktion (`.quizx`)
  - [x] T11.3 `ShouldExcludeFromShare()` und `CopyFolderContents()` erweitert

## Phase 2e: quiz.js Stack

- [x] **T12** `static/portal/` - Gemeinsame Assets (Dateien, Endpoints in T10)
  - [x] T12.1 `quiz.js` - QuizRunner Klasse (~250 Zeilen)
  - [x] T12.2 `quiz.css` - OpenCloud-Design (Fragen, Optionen, Ergebnis)

- [x] **T13** Template-Renderer (templates/quizzes/)
  - [x] T13.1 `multiple-choice.quizx` - Vorlage
  - [x] T13.2 `multiple-select.quizx` - Vorlage
  - [x] T13.3 `text-input.quizx` - Vorlage
  - [x] T13.4 `self-rating.quizx` - Vorlage

## Phase 2f: Progress-API

- [x] **T14** `quiz.go` - Fortschritt (bereits implementiert)
  - [x] T14.1 `GET /portal/admin/api/progress` - AdminGetProgress
  - [x] T14.2 Schüler-Status aggregieren (GetProgressMatrix)
  - [x] T14.3 Heatmap-Daten generieren (ProgressMatrix struct)
  - [x] T14.4 Für v2-Quizzes erweitern (UNION über quiz_activities + quizzes Tabellen)

- [x] **T15** `progress_test.go` - Tests
  - [x] T15.1 Einzelner Schüler (TestProgressMatrix_SingleStudent)
  - [x] T15.2 Klassenfortschritt (TestProgressMatrix_ClassProgress)
  - [x] T15.3 Aggregation (TestProgressMatrix_Aggregation)
  - [x] T15.4 Leere Distribution (TestProgressMatrix_EmptyDistribution)
  - [x] T15.5 Mehrere Distributionen (TestProgressMatrix_MultipleDistributions)
  - [x] T15.6 Status-Übergänge (TestProgressMatrix_StatusTransitions)

## Phase 2g: Integration & E2E

- [x] **T16** `quiz_integration_test.go`
  - [x] T16.1 Deployer sendet Quiz-Daten an API (TestShareWithQuiz_QuizInDB, TestQuizNotInStudentShare)
  - [x] T16.2 Schüler ruft Quiz ab (TestServeQuizV2)
  - [x] T16.3 Schüler beantwortet Quiz (TestSubmitQuizV2)
  - [x] T16.4 Dozent ruft Fortschritt ab (TestProgressAPI)
  - [x] T16.5 Vollständiger Lifecycle (TestQuizLifecycle)

- [x] **T17** `quiz_e2e_test.go`
  - [x] T17.1 Vollständiger Lifecycle (TestE2E_FullQuizLifecycle):
    - Deployer erstellt Distribution mit Quiz
    - Quiz in DB gespeichert, nicht in Schüler-Share
    - Schüler ruft Quiz ab (GET /portal/quiz/v2/{id})
    - Schüler beantwortet Quiz (100% Score)
    - Ergebnis in DB mit attempt_count=1
    - Zweiter Versuch: 33% Score, attempt_count=2
  - [x] T17.2 Progress-Tracking (TestE2E_MultipleStudentsProgress):
    - 3 Schüler: alice=passed, bob=failed, charlie=not_started

## Phase 3: Template-Katalog

**Zweck:** Fertige Quiz-Vorlagen (Markdown + Renderer) zentral bereitstellen.
Dozent kopiert Template → passt Markdown an → hat funktionierendes Quiz.

- [x] **T18** Template-Share (OpenCloud-Ordner mit Vorlagen)
  - [x] T18.1 Konfiguration `CLASSES_QUIZ_TEMPLATES_SHARE` (config.go: QuizTemplates.SharePath)
  - [x] T18.2 Backend-API für Templates:
    - `GET /api/v1/classes/templates` - Liste verfügbarer Templates
    - `POST /api/v1/classes/templates/copy` - Template in Zielordner kopieren
  - [x] T18.3 Sample-Templates in `templates/quiz-catalog/`:
    - `multiple-choice/` - Vorlage + Renderer
    - `text-input/` - Vorlage + Renderer
    - `self-rating/` - Vorlage + Renderer
  - [ ] T18.4 Template-Browser im Deployer (Web-Extension UI) - OPTIONAL

---

## Abhängigkeiten

```
T1 ──▶ T2 ──▶ T3       (Parser)
         │
         ▼
T4 ──▶ T5              (Web-Extension/Deployer)
         │
         ▼
T6 ──▶ T7 ──▶ T8       (Datenbank)
         │
         ▼
T11 ─────────┐
         │   │
         ▼   ▼
T9 ──▶ T10 ◀── T12     (Server: T12=quiz.js muss vor T10 fertig sein)
         │
         ▼
T13                    (Template-Renderer für Katalog)
         │
         ▼
T14 ──▶ T15            (Progress-API)
         │
         ▼
T16 ──▶ T17            (Tests)
         │
         ▼
T18                    (Template-Katalog, Phase 3)
```

**Kritischer Pfad:** T1 → T4 → T6 → T9 → T12 → T10 → T14 → T16

---

## Referenz

Vollständiger Plan mit Architektur, Testarchitektur und Code-Beispielen:
`/home/flash/.claude/plans/ethereal-strolling-gadget.md`
