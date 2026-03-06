# OpenCloud Classes - Deployment Guide

Dokumentation aller Modifikationen an OpenCloud für das Deployment von `classes.brandis.eu`.

## Voraussetzungen

- OpenCloud läuft unter `cloud.brandis.eu`
- Traefik als Reverse-Proxy mit Let's Encrypt
- Docker Compose Setup unter `/data/opencloud_full/`

---

## 1. Content Security Policy (CSP)

**Datei:** `/data/opencloud_full/config/opencloud/csp.yaml`

Die CSP muss erweitert werden, damit der Browser Anfragen an die Classes-API erlaubt.

```yaml
directives:
  connect-src:
    - '''self'''
    - 'blob:'
    # ... bestehende Einträge ...
    - 'https://classes.brandis.eu/'   # <-- NEU
```

**Grund:** Ohne diesen Eintrag blockiert der Browser fetch-Requests von der Web-Extension an `classes.brandis.eu` mit der Fehlermeldung:
```
Refused to connect to 'https://classes.brandis.eu/...' because it violates the Content Security Policy directive: "connect-src ..."
```

---

## 2. Docker Compose - classes.yml

**Datei:** `/data/opencloud_full/classes.yml`

Neue Compose-Datei für den Classes-Service:

```yaml
services:
  classes:
    build:
      context: /data/opencloud_classes/services/classes
      dockerfile: Dockerfile
    container_name: opencloud-classes
    networks:
      opencloud-net:
    environment:
      # Auth
      - CLASSES_ADMIN_TOKEN=${CLASSES_ADMIN_TOKEN:-}
      - CLASSES_PORTAL_JWT_SECRET=${CLASSES_JWT_SECRET:-change-me}

      # OpenCloud Verbindung
      - CLASSES_PUBLIC_URL=https://${OC_DOMAIN:-cloud.brandis.eu}
      - CLASSES_GATEWAY_ADDR=opencloud:9142

      # Logging
      - CLASSES_LOG_LEVEL=${LOG_LEVEL:-info}
      - CLASSES_LOG_PRETTY=${LOG_PRETTY:-false}

      # CORS für Browser-Requests
      - CLASSES_CORS_ORIGINS=${CLASSES_CORS_ORIGINS:-}
    volumes:
      - classes-data:/app/data
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.classes.rule=Host(`${CLASSES_DOMAIN:-classes.brandis.eu}`)"
      - "traefik.http.routers.classes.entrypoints=https"
      - "traefik.http.routers.classes.tls.certresolver=letsencrypt"
      - "traefik.http.services.classes.loadbalancer.server.port=9181"
    restart: unless-stopped

volumes:
  classes-data:

networks:
  opencloud-net:
    external: true
    name: opencloud_full_opencloud-net
```

---

## 3. Environment Variables (.env)

**Datei:** `/data/opencloud_full/.env`

Folgende Einträge hinzufügen:

```bash
# Classes Service
CLASSES=:classes.yml
CLASSES_DOMAIN=classes.brandis.eu
CLASSES_JWT_SECRET=<zufälliger-secret-key>
CLASSES_ADMIN_TOKEN=<admin-bearer-token>
CLASSES_CORS_ORIGINS=https://cloud.brandis.eu
```

| Variable | Beschreibung |
|----------|--------------|
| `CLASSES` | Aktiviert classes.yml in docker-compose |
| `CLASSES_DOMAIN` | Domain für Traefik-Routing |
| `CLASSES_JWT_SECRET` | JWT-Signierung für Portal-Sessions |
| `CLASSES_ADMIN_TOKEN` | Bearer-Token für Admin-API |
| `CLASSES_CORS_ORIGINS` | Erlaubte Origins für Browser-Requests |

---

## 4. Web-Extension Deployment

**Datei:** `/data/opencloud_full/classes-extension.yml`

Init-Container der die Web-Extension in OpenCloud einbindet:

```yaml
services:
  classes-extension-init:
    build:
      context: /data/opencloud_classes/services/web-extension
      dockerfile: Dockerfile
    volumes:
      - opencloud-web-apps:/apps
    depends_on:
      opencloud:
        condition: service_started

volumes:
  opencloud-web-apps:
    external: true
    name: opencloud_full_opencloud-web-apps
```

**In .env aktivieren:**
```bash
CLASSES_EXTENSION=:classes-extension.yml
```

---

## 5. OpenCloud Web-Apps Volume

Die Web-Extension wird als JSON-Manifest in das shared Volume gemountet:

```
/apps/classes/manifest.json
/apps/classes/js/classes-<hash>.js
```

OpenCloud lädt Extensions automatisch aus `/apps/*/manifest.json`.

---

## 6. Deployment-Befehle

### Code synchronisieren
```bash
rsync -avz --delete \
  /data/source/gitapps/opencloud_classes/services/classes/ \
  root@cloud.brandis.eu:/data/opencloud_classes/services/classes/

rsync -avz --delete \
  /data/source/gitapps/opencloud_classes/services/web-extension/ \
  root@cloud.brandis.eu:/data/opencloud_classes/services/web-extension/
```

### Container neu bauen und starten
```bash
cd /data/opencloud_full

# Classes Backend
docker compose build classes
docker compose up -d classes

# Web-Extension
docker compose build classes-extension-init
docker compose up classes-extension-init

# OpenCloud neustarten (für CSP-Änderungen)
docker compose restart opencloud
```

### Logs prüfen
```bash
docker logs -f opencloud-classes
```

---

## 7. Verifikation

### Health-Check
```bash
curl -s https://classes.brandis.eu/healthz
```

### CORS-Test
```bash
curl -sI -X OPTIONS "https://classes.brandis.eu/api/v1/classes/preview" \
  -H "Origin: https://cloud.brandis.eu" \
  -H "Access-Control-Request-Method: POST"
```

Erwartete Antwort:
```
HTTP/2 200
access-control-allow-origin: https://cloud.brandis.eu
access-control-allow-methods: POST
```

### CSP-Check
```bash
curl -sI https://cloud.brandis.eu/ | grep content-security-policy
```

Sollte `https://classes.brandis.eu/` in `connect-src` enthalten.

---

## Zusammenfassung der Änderungen

| Datei | Änderung |
|-------|----------|
| `config/opencloud/csp.yaml` | `classes.brandis.eu` zu `connect-src` |
| `.env` | `CLASSES*` Variablen |
| `classes.yml` | Neuer Service |
| `classes-extension.yml` | Web-Extension Init-Container |

---

## Troubleshooting

### "Netzwerkfehler, failed to fetch"
- CORS-Origins prüfen: `CLASSES_CORS_ORIGINS` muss OpenCloud-Domain enthalten
- Container-Logs prüfen: `docker logs opencloud-classes`

### "CSP violation" im Browser
- CSP-Config aktualisieren und OpenCloud neustarten
- Browser-Cache leeren (Ctrl+Shift+R)

### Extension erscheint nicht
- Volume-Mount prüfen: `docker exec opencloud_full-opencloud-1 ls /apps/classes/`
- Browser-Cache leeren
