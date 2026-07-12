# Task: Lernthema-Verteilung über Classes integrieren

## Aktueller Stand
- **Backend**: `POST /api/v1/classes/share-thema` existiert, erstellt Distribution mit `type: "learn"`, speichert Shares ohne Public-Link (classes rendert Inhalte selbst aus dem Space)
- **Backend**: `ServeThema` in `thema.go` rendert Inhalte (seite.md + .task files) mit JWT-Token
- **Portal**: Zeigt Thema-Link in Aufgabenkachel, wenn Distribution type=learn
- **Web Extension**: `ShareThemaModal.vue` existiert, zeigt Thema/Klassenliste/Gültigkeitsdauer
- **Web Extension**: Action `share-thema` ist registriert, sichtbar nur auf Ordnern mit `oc:oy.app` Metadata (Leaf-Thema-Ordner aus FolderViews)

## Probleme / Fehlende Integration

### 1. Web Extension: Kein Unterschied zwischen Share und Thema im Dialog
- **Aktuell**: Der "Verteile an Klasse"-Dialog und der "Thema verteilen"-Dialog sehen fast gleich aus
- **Soll**: Der Thema-Dialog soll klar als "Lernthema: {Name}" gekennzeichnet sein
- **Soll**: Keine "Nur bereitstellen"-Checkbox — Themen werden IMMER nur bereitgestellt (read-only, keine Kopie)
- **Soll**: Klassenauswahl aus `.classes/` auch im Thema-Dialog (aktuell fehlt)

### 2. Web Extension: Thema-Handler nutzt nicht die neue Klassen-Selectbox
- `themaHandler` ruft `fetchPreview` ohne `classFile` auf und nutzt nicht die `.classes/`-Auswahl
- Muss wie `handler` (share-with-class) die reactive Preview mit Klassen-Selectbox nutzen
- `shareThema` API-Call muss `class_file` Parameter mitsenden

### 3. Backend: ShareThema nutzt nicht `.classes/` Auswahl
- `ShareThema()` in classes.go nutzt noch `ScanFolder` direkt
- Muss `class_file` Parameter akzeptieren (wie `ShareWithClass`)
- Kein `readonly`-Parameter nötig (ist immer read-only)

### 4. Portal: Thema-Kachel braucht eigenes Sub-Item
- **Aktuell**: Aufgabenkachel zeigt Thema-Link als normalen Share-Link
- **Soll**: Eigenes Sub-Item/Icon in der Aufgabenkachel das klar als "Lernthema" erkennbar ist (z.B. Buch-Icon 📖)
- **Soll**: Klick öffnet den Thema-Renderer (`/portal/thema/{distributionId}?token=...`)

## Umsetzungsplan

### Phase 1: Frontend (web-class-deployer)
1. `ShareThemaModal.vue` erweitern:
   - Header "Lernthema: {Name}" statt nur "Thema"
   - Klassen-Selectbox aus `.classes/` (wie ShareWithClassModal)
   - Keine "Nur bereitstellen"-Checkbox
   - Reactive Preview wie in share-with-class handler
2. `themaHandler` in index.ts:
   - `fetchPreview` mit Klassen-Selectbox und `onClassChanged`
   - `shareThema` mit `class_file` Parameter
3. `shareThema` API-Funktion: `class_file` Parameter hinzufügen

### Phase 2: Backend (classes service)
1. `ShareThemaRequest`: `class_file` Parameter hinzufügen
2. `ShareThema()`: `.classes/`-Auswahl unterstützen (wie ShareWithClass)

### Phase 3: Portal
1. Aufgabenkachel: Thema-Typ erkennen und eigenes Sub-Item rendern
2. Buch-Icon + "Lernthema" Label
3. Link zum Thema-Renderer
