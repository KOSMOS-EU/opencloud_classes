# Deploy-Fixes für neue Instanzen

## Problem: "Failed to fetch" im Classes Deployer (Web-App)

**Ursache:** Die Web-App `classes` braucht die `classesApiUrl` in der OpenCloud `apps.yaml`. Ohne Config greift der Fallback auf die alte Domain.

**Fix:** In `config/opencloud/apps.yaml` auf dem Server:
```yaml
classes:
  config:
    classesApiUrl: "https://classes.<superdomain>/api/v1/classes"
```

OpenCloud neustarten damit die Config geladen wird.

**Im Deploy-Repo:** `compose/config/opencloud/apps.yaml` enthält jetzt `__CLASSES_DOMAIN__` Platzhalter, wird von `deploy.sh` gerendert.

---

## Problem: "unknown client_id: classes" beim OIDC Login

**Ursache:** Der OIDC-Client `classes` muss im OpenCloud IDP registriert sein. Der IDP liest die Clients aus `opencloud.yaml` (`idp.clients`), NICHT aus `identifier-registration.yaml` (die wird bei jedem Start neu generiert).

**Fix auf laufender Instanz:**
```bash
# opencloud.yaml patchen (Python auf dem Host)
python3 -c "
import yaml
with open('/data/config/opencloud.yaml') as f:
    cfg = yaml.safe_load(f)
cfg['idp']['clients'] = [
    # ... alle Default-Clients + classes Client
    {'id': 'classes', 'name': 'Classes Portal', 'trusted': True,
     'secret': '<CLASSES_OIDC_CLIENT_SECRET>',
     'redirect_uris': ['https://classes.<domain>/portal/admin/callback'],
     'origins': ['https://classes.<domain>']}
]
with open('/data/config/opencloud.yaml', 'w') as f:
    yaml.dump(cfg, f, default_flow_style=False, allow_unicode=True)
"
# Dann Container recreaten (nicht nur restart!)
cd /data/opencloud_podman && podman compose up -d opencloud
```

**Im Deploy-Repo:** `compose/config/patch-idp-clients.sh` wird automatisch nach `opencloud init` ausgeführt und patcht `opencloud.yaml` mit den Clients aus `idp-extra-clients.yaml`.

---

## Wichtig: identifier-registration.yaml

Diese Datei unter `/data/data/idp/tmp/identifier-registration.yaml` wird bei jedem Start von `opencloud server` aus `opencloud.yaml` NEU GENERIERT. Manuelle Änderungen daran gehen verloren! Immer `opencloud.yaml` → `idp.clients` bearbeiten.
