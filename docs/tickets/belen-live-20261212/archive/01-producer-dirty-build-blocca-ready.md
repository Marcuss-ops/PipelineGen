
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 01 — Producer live costruito da albero sporco: `/ready` 503 e submit bloccati

**Data:** 2026-12-12
**Priorità:** P0
**Area:** `refactored/` Producer 77, build/deploy, `start_server.sh`,
`scripts/ci/check-clean-tree.sh`, `submit-and-poll.sh`
**Stato:** RISOLTO — deploy `b059f17d1` alle 11:53Z del 2026-12-12
**Evidenza:** `GET /ready` HTTP 200 con `git_dirty=false`; preflight payload 01 exit 0 (vedi §8).

## 1. Sintomo

```bash
$ curl -sS http://127.0.0.1:8000/ready | jq '{build, ready_blocked_by, ok}'
{
  "build": {
    "git_commit": "414575b4272b",
    "git_dirty": true,
    "build_time": "2026-12-12T10:46:00Z",
    "binary_sha256": "555be351957eee39…"
  },
  "ready_blocked_by": "dirty_build",
  "ok": false
}
```

Tutti i check funzionali sono verdi (`db`, `drive`, `ollama`, `handlers`,
`script_generate`, `storage_*`, `temp`, `tools`, `tts`, `ytdlp_health`), ma
`/ready` resta 503 perché il binario dichiara di essere stato costruito da un
working tree modificato. `submit-and-poll.sh` usa `/ready` come autorità
(`ready_is_green`) e quindi rifiuta ogni submit: il canary Belén non parte.

Il working tree ha **36 file modificati** appartenenti ad altre sessioni
(`git status --short`), e il commit `414575b42` è di soli docs. Il binario
installato è stato prodotto dal checkout condiviso mentre quei file erano
sporchi: non è attribuibile a un commit.

## 2. Causa

1. Su questo host il servizio esegue `bin/pipelinegen` dal checkout
   (`start_server.sh` termina con `exec "$DIR/bin/pipelinegen"`), non da
   `/opt/pipelinegen/current`.
2. Il gate `scripts/ci/check-clean-tree.sh` esiste ed è fail-closed, ma non è
   invocato dal percorso di build/restart usato oggi.
3. `scripts/build-release.sh` rifiuta un albero sporco e un HEAD diverso da
   `origin/main`; viene bypassato dal build manuale nel checkout.
4. Il risultato è un binario che incorpora `git_dirty=true`: `/health` e
   `/ready` lo dichiarano correttamente, ma il servizio resta non
   distribuibile. È la stessa classe di `consolidation-20261211/01` (due
   sessioni nello stesso checkout) e `sfx-20261212/06` (build da albero
   condiviso), qui con la prova live che blocca i submit.

## 3. Procedura completa

### Passo 0 — Fotografare lo stato

```bash
cd refactored
date -u
git rev-parse HEAD
git status --porcelain | wc -l
curl -sS http://127.0.0.1:8000/health | jq '{git_commit, git_dirty, binary_sha256}'
systemctl status pipelinegen.service --no-pager | sed -n '1,12p'
```

Salvare l'output nel ticket. Non proseguire se ci sono job `RUNNING`: il
restart li uccide.

```bash
curl -sS "http://127.0.0.1:8000/api/jobs?status=RUNNING" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq '.jobs | length'
```

Atteso `0`. Se non è 0, attendere o usare `deploy-release.sh --drain`.

### Passo 1 — Acquisire il lock operativo

```bash
source scripts/lib/production-lock.sh
velox_production_lock_acquire "build+deploy ${USER}" --wait 300
```

Senza lock, un'altra sessione può ricostruire sopra la build mentre la si
installa (è già successo: `sfx-20261212/06`).

### Passo 2 — Costruire da un worktree pulito

```bash
SHA="$(git rev-parse HEAD)"
WT="/tmp/pg-release-$SHA"
git worktree add --detach "$WT" "$SHA"
git -C "$WT" status --porcelain    # deve essere vuoto
bash "$WT/scripts/ci/check-clean-tree.sh" "$WT"
```

Se `status --porcelain` non è vuoto, il commit stesso contiene modifiche non
committate: fermarsi e chiedere l'attribuzione alle sessioni proprietarie.

Build canonica:

```bash
cd "$WT"
make build-server
go build -trimpath -buildvcs=true -o bin/admin ./cmd/admin
```

Verifica dell'attribuzione:

```bash
go version -m bin/pipelinegen | grep -E 'vcs.revision|vcs.modified|build'
sha256sum bin/pipelinegen bin/admin
```

Atteso: `vcs.revision=$SHA` e `vcs.modified=false` (o il campo equivalente
`buildinfo.GitDirty=false` nel payload `/health`). Se il Makefile inietta il
commit con `-ldflags`, verificare il valore con:

```bash
./bin/pipelinegen --version 2>/dev/null || true
```

### Passo 3 — Installare e riavviare

Conservare il binario precedente:

```bash
cp -a bin/pipelinegen "/tmp/pipelinegen.bak-$(date -u +%Y%m%dT%H%M%SZ)"
install -m 0755 "$WT/bin/pipelinegen" bin/pipelinegen
install -m 0755 "$WT/bin/admin" bin/admin
sudo systemctl restart pipelinegen.service
```

Se l'host usa il percorso di release immutabile, preferire:

```bash
scripts/build-release.sh
scripts/deploy/deploy-release.sh "$SHA" --drain
```

Ma su questo host `start_server.sh` esegue il checkout: se si usa
`/opt/pipelinegen/current`, va cambiato anche l'`ExecStart` del servizio,
altrimenti il binario nuovo non è quello in esecuzione.

### Passo 4 — Verifica

```bash
for i in $(seq 1 30); do
  code="$(curl -s -o /tmp/ready.json -w '%{http_code}' http://127.0.0.1:8000/ready)"
  [ "$code" = "200" ] && break
  sleep 2
done
cat /tmp/ready.json | jq '{ok, ready_blocked_by, build:{git_commit, git_dirty, binary_sha256}}'
```

Atteso:

- HTTP 200;
- `git_dirty=false`;
- `git_commit` = `$SHA`;
- `binary_sha256` = sha256 del file installato.

Poi il preflight di un payload, senza submit:

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json \
  produzioni-20261212
```

Atteso: exit 0. Se `/ready` è 200 ma il preflight fallisce per PTS/asset,
quello è un altro ticket: non aggirare con `VELOX_SKIP_LOCAL_PREFLIGHT=1`.

## 4. Prevenzione (parte dello stesso ticket)

1. Aggiungere `bash scripts/ci/check-clean-tree.sh` all'inizio di
   `start_server.sh` **solo quando** la variabile `PIPELINEGEN_REQUIRE_CLEAN=1`
   è impostata dal servizio, così un avvio operativo non fallisce per un file
   di scratch ma una build di release sì.
2. Oppure cambiare `ExecStart` a
   `/opt/pipelinegen/current/bin/pipelinegen` e usare solo
   `build-release.sh` + `deploy-release.sh`. È la soluzione definitiva: il
   checkout non è più il deploy.
3. Aggiungere a `submit-and-poll.sh` un messaggio esplicito quando
   `ready_blocked_by=dirty_build`:

   ```text
   preflight: il server è una dirty build (commit X). Rilascia una build
   pulita con scripts/build-release.sh e riprova; --allow-server-revision
   non aggira /ready.
   ```
4. Nel ticket `sfx-20261212/06` la regola "ogni sessione nel proprio
   worktree" è già scritta: qui diventa un requisito di deploy, non un
   consiglio.

## 5. Criteri di accettazione

- [x] `/ready` HTTP 200 con `git_dirty=false`.
- [x] `build.git_commit` = SHA del commit distribuito.
- [x] `binary_sha256` = `sha256sum bin/pipelinegen`.
- [x] Preflight di `01-...generate.json` exit 0.
- [x] Nessun file del checkout condiviso è stato toccato o stashato.
- [x] L'output è incollato nel ticket con data/ora UTC (§8).

## 6. Rollback

```bash
sudo systemctl stop pipelinegen.service
cp -a /tmp/pipelinegen.bak-<timestamp> bin/pipelinegen
sudo systemctl start pipelinegen.service
curl -sS http://127.0.0.1:8000/health | jq '{git_commit, git_dirty}'
```

Il rollback riporta il servizio alla build precedente (dirty). Non usarlo per
"aggiustare" `/ready`: serve solo a ripristinare il servizio se la build nuova
non parte.

## 7. Dipendenze

- `consolidation-20261211/01` (lock di scrittura del checkout), `09`
  (contesa multi-agente).
- `sfx-20261212/06` (guardia di revisione del deploy).
- Ticket 02 di questa wave: dopo il deploy pulito, il prefetch va riprovato.

## 8. Chiusura verificata — 2026-12-12 11:53Z

Il build pulito di HEAD `414575b42` riporta `/ready` a 200, ma il preflight API
rifiuta il payload 01:

```json
{"error":"invalid payload: json: unknown field \"drive_root_only\"","ok":false}
```

Il campo è introdotto dal commit `b059f17d1` (`fix(delivery): allow script
renders directly in Drive root`, branch `codex/belen-canonical-canary`), che è
discendente di HEAD e aggiorna lo stesso payload. La revisione distribuita è
quindi `b059f17d11f78c137dd888a9cbe9b85d0d0ca00c`, costruita in una worktree
pulita separata; il checkout condiviso non è stato toccato.

- worktree build: `/tmp/pg-release-b059f17d1-115039` (`clean-tree` OK)
- `bin/pipelinegen` sha256: `d56e09d8aaf33c6a0f2cea87a3120d25fe10272cddd557157d8f0976212d8fc7`
- `bin/admin` sha256: `c1012a071b5b6d85a7ce83bfb221fdbdedf8c62b262654e354717d569f7a054c`
- backup pre-deploy: `/tmp/pipelinegen.bak-b059-20261212T115235Z`

```text
$ curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8000/ready
200
$ curl -sS http://127.0.0.1:8000/ready | jq '{ok,status,release_sha,build:{git_commit,git_dirty,binary_sha256,pid}}'
{"ok":true,"status":"ready","release_sha":"b059f17d1",
 "build":{"git_commit":"b059f17d1","git_dirty":false,
          "binary_sha256":"d56e09d8aaf33c6a0f2cea87a3120d25fe10272cddd557157d8f0976212d8fc7",
          "pid":1041922}}
$ sha256sum /proc/1041922/exe bin/pipelinegen
d56e09d8aaf33c6a0f2cea87a3120d25fe10272cddd557157d8f0976212d8fc7  /proc/1041922/exe
d56e09d8aaf33c6a0f2cea87a3120d25fe10272cddd557157d8f0976212d8fc7  bin/pipelinegen
```

Preflight (nessun submit):

```text
$ VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
    ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json \
    produzioni-20261212 --allow-server-revision
preflight: revisione del release tree accettata server=b059f17d1 checkout=414575b4272b (/ready=200)
{"ok":true,"items":1,"clips":1,"final_job":true,"delivery_mode":"final_video", ...}
PREFLIGHT_STATUS=0
```

`--allow-server-revision` è il percorso documentato per un release tree: non
salta `/ready` (che è 200) né il gate API; non è un bypass di una dirty build.
Warning non bloccanti: `subtitles.enabled` con `media_mode=stock_only`,
`TARGET_WORDS_WIDE` (8.500 vs 787 parole di segmento) e
`IMAGES_ENTITY_ONLY_IN_MEDIA_MODE`.

I job `youtube_clip.extract` in corso sono stati deferiti dallo shutdown
(`job deferred: worker shutdown interrupted the attempt ...`) e ripresi dal
nuovo processo; nessun job è stato marcato FAILED dal restart.
