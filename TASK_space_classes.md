# Task: Klassenlisten aus Space-Root `.classes/` Verzeichnis

## Ziel
Klassenlisten werden nicht mehr aus dem lokalen Ordner gesucht, sondern zentral aus einem `.classes/` Verzeichnis unterhalb des Space-Roots gelesen. Die verfügbaren Klassen werden als Selectbox im ShareWithClassModal angeboten.

## Aktueller Stand
- Der Classes-Service sucht Klassenlisten (`.md` Dateien) im selben Ordner wie die zu verteilende Ressource
- Ordner müssen manuell vorbereitet werden (Klassenliste als `.md` im Ordner)

## Neues Verhalten
- Unterhalb jedes Space-Roots gibt es ein `.classes/` Verzeichnis
- Darin liegen `.md`-Dateien, benannt nach Klassenbezeichnung (z.B. `5a.md`, `7b.md`, `Informatik-AG.md`)
- Jede `.md` enthält die Schülerliste (ein Name pro Zeile, wie bisher)
- Beim Öffnen des "Verteile an Klasse"-Dialogs werden alle `.md`-Dateien aus `.classes/` gelesen und als Selectbox angeboten
- Der Benutzer wählt die Zielklasse aus der Selectbox statt sie im Ordner vorzufinden

## Betroffene Komponenten

### Backend (classes Service)
- `POST /api/v1/classes/preview`: Statt Klassenliste im Ressourcen-Ordner suchen → `.classes/` im Space-Root auflisten, alle verfügbaren Klassen zurückgeben
- Neuer Parameter `class_file` im Request (ausgewählte Klasse aus Selectbox)
- `POST /api/v1/classes/share`: `class_file` Parameter entgegennehmen

### Frontend (web-class-deployer)
- `ShareWithClassModal.vue`: Selectbox für Klassenauswahl hinzufügen
- `index.ts`: `fetchPreview` anpassen — gibt jetzt Liste aller verfügbaren Klassen zurück
- `createShares`: `class_file` Parameter mitsenden

## Verteilmodus: Duplizieren vs. Bereitstellen

### Aktuell
- Nur Modus "Duplizieren": jeder Schüler bekommt eine eigene schreibbare Kopie des Ordners

### Neu: Checkbox `[x] Nur bereitstellen`
- **An (Standard)**: Nur-Lese-Zugriff auf das Original-Share wird dem Schüler gegeben. Keine Kopie, kein eigener Ordner. Schüler sieht das Original read-only.
- **Aus**: Bisheriges Verhalten — jeder Schüler bekommt eine eigene schreibbare Kopie (Duplizieren)

### Betroffene Komponenten
- `ShareWithClassModal.vue`: Checkbox `[x] Nur bereitstellen` hinzufügen (default: an)
- `POST /api/v1/classes/share`: Neuer Parameter `readonly: bool` (default: true)
- Backend: Bei `readonly=true` → Read-Only-Share auf Original erstellen statt Ordner zu kopieren
- Backend: Bei `readonly=false` → wie bisher duplizieren

## Vorteile
- Kein Vorbereiten von Ordnern nötig
- Klassenlisten zentral pro Space gepflegt
- Jeder Ordner im Space kann an jede Klasse verteilt werden
- Lehrer kann schnell Materialien bereitstellen ohne Kopien (read-only)
- Duplizieren weiterhin möglich für Aufgaben die Schüler bearbeiten sollen
