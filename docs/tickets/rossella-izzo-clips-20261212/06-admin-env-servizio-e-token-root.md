# 06 — `admin` vuole l'ambiente del servizio; le run `sudo` riscrivono il token come root

**Data:** 2026-12-12
**Priorità:** P2 (blocca i comandi admin fuori dalla unit, corrompe i permessi dell'utente)
**Osservato durante:** `index-drive-clip` e `folder-path-backfill` del batch
**Area:** `ops/jobs/garlasco_20261204/run-with-service-env.sh`, `scripts/with-velox-auth`,
`cmd/admin/`, `~/.config/velox/token.json`
**Stato:** PARZIALE (2026-12-12) — `scripts/admin-service-env` creato (cwd stabile, env del servizio, ripristino owner del token); spostare `VELOX_TOKEN_FILE` in `/etc/velox` è configurazione di deploy, non codice.

---

## 1. Cosa è successo

Due sintomi collegati.

**(a) Senza ambiente del servizio il CLI fallisce.**

```text
drive uploader not configured
canonical AssetCommitter is required
```

`bin/admin` carica la config e ha bisogno dei segreti che stanno nella systemd unit
(`VELOX_DELIVERY_HMAC_SECRET`, token admin, credenziali Drive), che non esistono in una
shell interattiva. L'unico modo per averli è leggere `/proc/<pid>/environ` del processo
`bin/pipelinegen --mode all`, che richiede `sudo`:

```bash
sudo bash ops/jobs/garlasco_20261204/run-with-service-env.sh bin/admin ...
```

**(b) La run sudo lascia `token.json` di proprietà di root.**

Dopo ogni batch:

```text
-rw------- 1 root root  /home/pierone/.config/velox/token.json
```

Il token OAuth Drive viene riscritto dal processo (refresh), e con `sudo` l'uid effettivo
è 0: il file cambia proprietario. Il run successivo **senza** sudo non può più
aggiornarlo → refresh fallito, 401 intermittenti che sembrano un problema di credenziali
invece che di permessi.

## 2. Causa

- (a) Il CLI non ha un modo dichiarato di caricare l'ambiente della unit: ogni operatore
  scopre `run-with-service-env.sh` per caso (è dentro `ops/jobs/garlasco_20261204/`, non in
  `scripts/`), e chi non lo usa ottiene errori che non nominano la causa reale.
- (b) `VELOX_TOKEN_FILE` punta a un file nella home dell'utente, ma il processo che lo
  riscrive gira come root. Non c'è nessun `chown`/`install -o` nel wrapper: la proprietà
  cambia come effetto collaterale del refresh.

## 3. Impatto

- Ogni batch richiede due comandi (sudo + chown) e la conoscenza di un percorso non
  documentato.
- Un 401 da token illeggibile è indistinguibile, nei log, da un token scaduto: mezz'ora
  persa a rigenerare credenziali che erano solo `chown`-ate male.

## 4. Fix

### 4.1 Un wrapper canonico, in `scripts/`

Spostare (o promuovere) il wrapper in `scripts/admin-service-env` e farne l'unico modo
documentato per invocare `admin`:

```bash
#!/usr/bin/env bash
set -Eeuo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID="${PIPELINEGEN_PID:-$(pgrep -f 'bin/pipelinegen --mode all' | head -1)}"
[[ -n "$PID" && -r "/proc/$PID/environ" ]] || {
  printf 'admin-service-env: /proc/%s/environ non leggibile (serve sudo)\n' "${PID:-?}" >&2; exit 2; }
mapfile -d '' -t ENVP < "/proc/$PID/environ"
cd "$REPO_ROOT"                      # ticket 05: cwd stabile
exec env -i "${ENVP[@]}" "$@"
```

Con: `HOME` esplicito, `VELOX_CREDENTIALS_FILE`/`VELOX_TOKEN_FILE` assoluti (oggi il
`HOME` in sandbox è `/home/pierone/freebuff_agents/profilo1`, quindi `~/...` non è la home
operativa), e un `trap` che ripristina la proprietà del token:

```bash
trap '[[ -f "${VELOX_TOKEN_FILE:-}" ]] && chown "$(id -u):$(id -g)" "$VELOX_TOKEN_FILE" 2>/dev/null || true' EXIT
```

Il `trap` è una toppa; la difesa vera è 4.2.

### 4.2 Il token non vive nella home dell'utente

Creare una copia di servizio:

```bash
sudo install -d -m 0750 -o pierone -g pipelinegen /etc/velox
sudo install -m 0640 -o pierone -g pipelinegen /home/pierone/.config/velox/token.json /etc/velox/token.json
```

e puntare `VELOX_TOKEN_FILE=/etc/velox/token.json` nella unit **e** nel wrapper. Il file
resta scrivibile dal processo (owner `pierone`) anche quando parte da sudo, perché la
directory e il file hanno un owner esplicito e `sudo` non li ricrea. Le credenziali
(`credentials.json`) sono di sola lettura: `0640 root:pipelinegen` va bene.

Aggiornare la documentazione operativa (`docs/operations/media-clip-discovery-and-review.md`
e il README dei job) con il comando unico:

```bash
sudo bash scripts/admin-service-env bin/admin index-drive-clip --manifest ...
```

### 4.3 Errori che nominano la causa

In `cmd/admin`, quando Drive non è configurato, l'errore deve dire **quale** variabile
manca e come caricarla:

```text
drive uploader not configured: VELOX_CREDENTIALS_FILE is empty.
Run through scripts/admin-service-env so the CLI inherits the systemd unit environment.
```

## 5. Verifica / criteri di accettazione

- [ ] `sudo bash scripts/admin-service-env bin/admin index-drive-clip --manifest <uno dei 66>` → successo, e `stat -c '%U:%G %a' /etc/velox/token.json` invariato dopo il run.
- [ ] `ls -l /home/pierone/.config/velox/token.json` → `pierone:pierone`, anche dopo 3 run sudo consecutivi.
- [ ] Un `admin` lanciato **senza** il wrapper produce un errore che nomina
      `scripts/admin-service-env`.
- [ ] `grep -rn "run-with-service-env.sh" docs/ ops/ | grep -v garlasco` → nessun
      riferimento sparso (o redirect documentato al nuovo wrapper).
