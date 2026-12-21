# SG-44 · `/tmp` tmpfs esaurito (`no space left on device`) e contesa tra suite Go concorrenti

**Stato:** Aperto  
**Priorità:** P1  
**Area:** `Makefile`, `scripts/ci/`, ambiente host `/tmp` (tmpfs 8 GB)  
**Correlati:** SG-15 (release isolata), SG-42 (gate disco e cache Go)

## Problema ed evidenza verificata

Durante la verifica pre-deploy del commit `fe8e78138` (righe 56160–56178 e 44529–44544 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`):

1. Il filesystem `/tmp` è un **tmpfs da 8,0 GB** arrivato a **7,1 GB usati (88%)**, lasciando solo 1000 MB liberi:
   ```text
   Filesystem      Size  Used Avail Use% Mounted on
   tmpfs           8.0G  7.1G 1000M  88% /tmp
   ```
2. Due suite `go test` concorrenti nello stesso workspace (una di `make verify-main`, una lanciata indipendentemente) hanno causato **104 occorrenze** di `no space left on device` durante il linking dei binari di test.
3. Anche quando non esauriva `/tmp`, la contesa tra processi `go build`/`go test` paralleli rallentava drasticamente la verifica (in particolare `archcheck.test` e la ricompilazione dopo la pulizia della cache Go fatta per SG-42).

## Causa radice

1. `go test` e `go build` usano di default `TMPDIR=/tmp`, che su questo host è RAM-backed (`tmpfs`) da soli 8 GB, mentre altri sottosistemi (`renderinggen/jobs`, dump diagnostici, artifact temporanei di test) scrivono anch'essi in `/tmp`.
2. Nessun lock di workspace serializza `make verify-main` / `go test ./...` quando due agenti o sessioni lavorano sulla stessa directory `refactored/`.
3. Non esiste un controllo preliminare di spazio su `$TMPDIR` prima che parta il linker di `go test`.

## Soluzione passo per passo

1. **Spostare `TMPDIR` (e `GOTMPDIR`) dei comandi CI/verify su disco persistente**, es. `${XDG_CACHE_HOME:-$HOME/.cache}/pipelinegen-gotmp` (o `/var/tmp/pipelinegen-gotmp`) invece di `/tmp`:
   - Nei target `make/verify.mk` e negli script di `scripts/ci/`, impostare:
     ```bash
     export GOTMPDIR="${GOTMPDIR:-/var/tmp/pipelinegen-gotmp}"
     mkdir -p "$GOTMPDIR"
     ```
   - Pulire automaticamente `$GOTMPDIR` solo sotto un lock esclusivo della suite (mai mentre un'altra esecuzione è attiva).
2. **Aggiungere una guardia di spazio minimo prima di `go test` / `make verify-main`**:
   - Controllare con `df -Pm "$GOTMPDIR"` che siano disponibili almeno `3072` MB liberi; se mancano, fallire subito con messaggio esplicito invece di compilare per minuti e fallire al link con `no space left on device`.
3. **Serializzare le suite `verify-main` nello stesso workspace con `flock`**:
   - Acquisire un lock dedicato al workspace (es. `$GOTMPDIR/.verify.lock`) in `verify-main` / script di test completi.
   - Con `flock -n`: uscire subito stampando il PID/comando che detiene già la suite (o attendere solo con flag esplicito `--wait`), evitando due `archcheck.test` e due `go test ./...` sovrapposti.
4. **Separare i binari di rendering da `/tmp`**:
   - I file temporanei di RenderingGen osservati nei log (`/tmp/renderinggen/jobs/...`) condividono la stessa tmpfs da 8 GB: verificare via config di RenderingGen se possano essere posizionati su disco dedicato o avere un cleanup immediato a fine job, così un job longform non sottrae spazio ai test (e viceversa).

## Test da aggiungere

1. Test shell in `scripts/tests/` per lo script di verify:
   - Simulando spazio insufficiente in `GOTMPDIR`, verificare uscita immediata non-zero con diagnostica chiara e senza invocare `go test`.
   - Simulando lock già detenuto da un altro processo, verificare che la seconda invocazione non parta in concorrenza.
2. Verifica manuale:
   - Eseguire `make verify-main` controllando `df -h /tmp` durante l'esecuzione: l'occupazione di `/tmp` non deve crescere per i binari di test Go.

## Criteri di chiusura

- [ ] `make verify-main` usa `GOTMPDIR` su disco (non `/tmp` tmpfs) e passa il check preliminare di spazio.
- [ ] Due esecuzioni concorrenti di `verify-main` non possono sovrapporsi silenziosamente sullo stesso workspace.
- [ ] Zero occorrenze di `no space left on device` in `make verify-main`.
- [ ] Inventario dei consumer principali di `/tmp` (`/tmp/renderinggen/...`) verificato e documentato.
