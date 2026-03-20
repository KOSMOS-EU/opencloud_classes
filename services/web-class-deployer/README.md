# OpenCloud Classes - Web Extension

Fügt einen **"Share with Class"** Eintrag zum Kontextmenü in OpenCloud Web hinzu.

## Features

- Rechtsklick auf einen Ordner → "Share with Class"
- Dialog zeigt:
  - Gefundene Klassenliste (CLASS.md, CLASS_*.md, Klasse_*.md)
  - Anzahl der Schüler
  - Aufklappbare Liste der Schüler-Kennungen
- Eingabefelder:
  - Aufgabenname (vorausgefüllt mit Ordnername)
  - Gültigkeit (1 Tag, 3 Tage, 1 Woche, etc.)
- Nach Bestätigung werden die Shares erstellt

## Installation

### Voraussetzungen

- OpenCloud mit Web-Extensions Support
- Classes Service läuft und ist erreichbar

### Deployment

1. Extension bauen:
   ```bash
   cd services/web-extension
   npm install
   npm run build
   ```

2. Compose-Datei kopieren:
   ```bash
   cp classes-extension.yml /data/opencloud_full/web_extensions/
   ```

3. In `/data/opencloud_full/.env` hinzufügen:
   ```
   EXTENSIONS=${EXTENSIONS:-}:web_extensions/classes-extension.yml
   ```

4. Neu starten:
   ```bash
   docker compose up -d --build
   ```

## Konfiguration

Die Extension kann über `WEB_OPTION_EXTERNAL_APPS` konfiguriert werden:

```yaml
environment:
  - WEB_OPTION_EXTERNAL_APPS=[{"id":"classes","path":"classes/web-app-classes.js","config":{"classesApiUrl":"https://classes.brandis.eu/api/v1/classes"}}]
```

## Entwicklung

```bash
# Dependencies installieren
npm install

# Development build mit watch
npm run build:w

# Type-Check
npm run check:types
```
