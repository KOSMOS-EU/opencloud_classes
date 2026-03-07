# Classes Service - Anstehende Updates

## Übersicht

| # | Feature | Priorität | Status |
|---|---------|-----------|--------|
| 1 | OpenCloud Styling | Mittel | Offen |
| 2 | Zwei Links (Web + DAV) | Hoch | Offen |
| 3 | Student Deletion | Mittel | Offen |
| 4 | Gruppen-basierte Admin-Auth | Hoch | Offen |
| 5 | External-Sites Integration | Niedrig | Offen |
| 6 | Abgelaufene Aufgaben ausblenden | Hoch | Offen |
| 7 | Zusätzliche Ablaufzeiten | Mittel | Offen |

---

## 1. OpenCloud Styling

**Ziel:** Portal-Design an OpenCloud angleichen

**Dateien:**
- `portal/src/assets/opencloud-theme.css` (NEU)
- `portal/src/App.vue`
- `portal/src/views/Login.vue`
- `portal/src/views/AdminLogin.vue`
- `portal/src/views/Dashboard.vue`
- `portal/src/views/AdminDashboard.vue`
- `portal/src/components/AssignmentCard.vue`

**Änderungen:**
- CSS Variables aus OpenCloud extrahieren
- Farben ersetzen: `#007bff` → `var(--oc-role-primary)`, etc.

---

## 2. Zwei Links pro Student (Web + DAV)

**Ziel:** Studenten sehen Web-Link UND WebDAV-Link

**Dateien:**
- `pkg/service/v0/classes.go` - SHARES.md Format (bereits implementiert, verifizieren)
- `pkg/reva/client.go` - ShareInfo.WebDAVURL (bereits vorhanden)

**Format:**
```
student001:
  Web: https://cloud.brandis.eu/s/{token}
  WebDAV: davs://cloud.brandis.eu/remote.php/dav/public-files/{token}/
  Passwort: abc123
```

---

## 3. Student Deletion

**Ziel:** Admins können Studenten im Portal löschen

**Backend:**
- `pkg/service/v0/db/store.go` - Interface: `DeleteStudent(ctx, id)`
- `pkg/service/v0/db/sqlite.go` - Implementation
- `pkg/service/v0/service.go` - Route: `DELETE /admin/students/{id}`

**Frontend:**
- `portal/src/stores/admin.ts` - `deleteStudent()` Funktion
- `portal/src/views/AdminDashboard.vue` - Delete-Button + Bestätigung

---

## 4. Gruppen-basierte Admin-Berechtigung

**Ziel:** User in OpenCloud-Gruppe "classes" → Classes-Admin

**Dateien:**
- `pkg/config/config.go` - `CLASSES_ADMIN_GROUP` Config
- `pkg/auth/groups.go` (NEU) - Graph API Abfrage
- `pkg/service/v0/service.go` - Middleware anpassen

**Flow:**
1. User hat OIDC Token
2. Classes ruft `GET /graph/v1.0/me?$expand=memberOf`
3. Prüft ob "classes" in memberOf
4. Wenn ja → Admin-Zugriff

---

## 5. External-Sites Integration

**Ziel:** Classes als App in OpenCloud-Menü

**Datei:** `/data/opencloud_full/config/opencloud/apps.yaml`

```yaml
external-sites:
  config:
    sites:
      - name: Classes
        url: "https://classes.brandis.eu/admin"
        target: _blank
        icon: school
```

---

## 6. Abgelaufene Aufgaben ausblenden

**Ziel:** Aufgaben die >1 Tag abgelaufen sind, nicht mehr anzeigen

**Backend:**
- `pkg/service/v0/db/sqlite.go` - Query anpassen:
  ```sql
  WHERE expires_at > datetime('now', '-1 day')
  ```

**Frontend (optional):**
- `portal/src/views/Dashboard.vue` - Client-seitige Filterung als Fallback

**Begründung:** Der Share-Link existiert nach Ablauf ohnehin nicht mehr.

---

## 7. Zusätzliche Ablaufzeiten im Web-Extension Dialog

**Ziel:** Kurzfristige Ablaufzeiten hinzufügen

**Datei:** `services/web-extension/src/components/ShareWithClassModal.vue`

**Neue Optionen:**
| Wert | Label |
|------|-------|
| 1 | 1 Stunde |
| 2 | 2 Stunden |
| 3 | 3 Stunden |
| 5 | 5 Stunden |
| 24 | 1 Tag |
| 48 | 2 Tage |
| 168 | 1 Woche |

---

## Verifizierung

- [ ] `make build` erfolgreich
- [ ] `make portal` erfolgreich
- [ ] `make deploy` auf Server
- [ ] Styling visuell prüfen
- [ ] Student löschen testen
- [ ] Gruppen-Auth testen (User mit/ohne "classes" Gruppe)
- [ ] Abgelaufene Aufgabe nach >1 Tag nicht mehr sichtbar
- [ ] Neue Ablaufzeiten im Dialog sichtbar

---

## Detailplan

Siehe: `.claude/plans/curious-marinating-yeti.md`
