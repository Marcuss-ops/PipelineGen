# 2026-12-18 — Integrazione #47/#46: problemi incontrati e risoluzioni

Sessione di implementazione dei punti Reachable dei ticket
[VeloxEditiingg #47](https://github.com/Marcuss-ops/VeloxEditiingg/issues/47)
(contratto inventory versionato, tupla mismatch, fixture) e
[#46](https://github.com/Marcuss-ops/VeloxEditiingg/issues/46)
(propagazione cancel). Ogni problema incontrato ha la sua sezione con
soluzione completa passo-passo.

## Esito sintetico

| # | Problema | Stato | Commit |
|---|----------|-------|--------|
| P1 | Contratto inventory legacy `[]string` senza versione né errori tipati | **RISOLTO** (produttore+Master) | `a850db3d9`, RenderingGen `feat(inventory,ticket47)` |
| P2 | Violazioni framegate senza tupla completa (identity/timebase) | **RISOLTO** | `a850db3d9` |
| P3 | Poll 404 non tipato: il produttore non distingue "job sparito" da transitorio | **RISOLTO** | `a850db3d9` |
| P4 | Cancel wire rotto: produttore invia `DELETE /api/v1/jobs/:id`, il Master espone solo `POST /api/v1/jobs/:id/cancel` | **RISOLTO** | `a850db3d9` |
| P5 | Push bloccato da `verify-format` (3 file driftati) | **RISOLTO** | `c63c85f78` |
| P6 | Push bloccato da `verify-no-secrets` (2 findings gitleaks) | **RISOLTO** | `c63c85f78` |
| P7 | Worktree condiviso con sessione concorrente: build transitoriamente rotto | **MITIGATO** (procedura) | — |

---

## P1 — Contratto inventory senza versione né errori tipati (#47 punto 2)

### Problema
`renderinggen.Client` esponeva solo `Capabilities() []string`: nessun
`contract_version`, nessuna data di emissione, nessun TTL, nessun flag
`copy_only`. Un consumatore non poteva distinguere un inventory **stale**
(da riprovare) da uno **deterministicamente assente** (fail-closed), né un
Master vecchio da uno nuovo.

### Soluzione (implementata)
1. Nuovo `internal/platform/renderinggen/inventory.go`:
   - `InventoryDocument{ContractVersion, MasterRevision, WorkerRevision, IssuedAt, TTLSeconds, Codecs, CopyOnly, Capabilities}`;
   - `ParseInventoryDocument` tollerante: array nudo legacy = versione 0
     (worker vecchio), oggetto versionato = percorso nuovo;
   - `InventoryError` con codici macchina: `INVENTORY_TIMEOUT`,
     `INVENTORY_UNREACHABLE`, `INVENTORY_HTTP_RETRYABLE`,
     `INVENTORY_HTTP_DETERMINISTIC`, `INVENTORY_MALFORMED`;
   - `ClassifyInventoryError` + `InventoryErrRetryable` per la decisione
     deterministic-vs-retryable senza parsing di prose.
2. `Client.Inventory(ctx)` con read timeout dedicato (15s) e HTTP client
   isolato, overridabile nei test.
3. Preflight (`RemoteFinalJobAdapter.readRendererInventory`): percorso
   versionato preferito, fallback legacy con wrap in `ClassifyInventoryError`;
   i verdetti fail-closed storici restano identici.

### Test
`inventory_test.go`: parse legacy/versionato, classificazione 503/timeout/
404/malformed, array vuoto come risposta reale (non "inventory assente").

### Lato Master — CHIUSO nella stessa sessione
L'emettitore era l'ultimo pezzo raggiungibile ed è stato implementato nel
modulo `RenderingGen/queue` (commit `feat(inventory,ticket47)`):
1. `model.InventoryDocument` + `BuildInventoryDocument`: la union capability
   e le derivazioni (codecs da `codec.*`, copy-only da
   `finaljob.copy_only.v1`) vengono SOLO da worker LIVE; `worker_revision`
   è la build VECCHIA della flotta (garanzia conservativa); `ttl_seconds`
   è la finestra di staleness.
2. `service.WorkerInventory` usa la STESSA classificazione di liveness di
   `WorkerCapabilities`.
3. `GET /capabilities` risponde col documento versionato; `master_revision`
   da `SetRevision` (flag `-queue-revision` di `queued`, pinnato dal
   pipeline di deploy allo SHA).
4. Client Go della queue: `Inventory()` legge il documento, `Capabilities()`
   mantiene la firma legacy su entrambe le forme del wire.
5. **Fixture di contratto condivisa**: `internal/server/testdata/
   inventory_contract_v1.json` (RenderingGen) specchiata in
   `internal/platform/renderinggen/testdata/` (PipelineGen): lo stesso file
   verifica il documento emesso dal Master e il parser del produttore —
   una sola fonte di verità del wire.

---

## P2 — Tupla mismatch incompleta nelle violazioni framegate (#47 punto 3)

### Problema
Le violazioni di finestra (`invalid_interval`, `window_past_source`,
`copy_lane_open_gop`, `copy_lane_start_not_keyframe`) riportavano solo
frame richiesti vs certificati: nessuna identity dell'artefatto, nessuna
timebase razionale certificata. Impossibile fare confronto deterministico
tra run e tra worker.

### Soluzione (implementata)
1. `Violation` esteso con `SourceSHA256`, `FPSNum`, `FPSDen`.
2. Helper `deterministicViolationCert(...)` che compone la tupla completa
   (identity + timebase certificata + source in/out + frame range + delta)
   e viene usato da tutte e quattro le violazioni elencate.
3. `TestFrameMismatchViolationCarriesFullTuple` blocca il contratto.

---

## P3 — Poll 404 non tipato (#47 punto 4, fixture)

### Problema
Un 404 sul poll veniva assorbito nella classificazione generica: il
produttore non poteva distinguere "job ripulito dal Master" (terminale per
quell'id, non riprovabile) da un fault transitorio del Master.

### Soluzione (implementata)
- Sentinella `ErrRemoteJobGone` + tipo `JobGoneError{JobID, Cause}` in
  `errors.go`; `pollWithWait` produce l'errore tipato su HTTP 404.
- Invariante testata (`TestPollClassifiesMissingJobAsGone`): il 404 unwrap
  a `ErrRemoteJobGone`, NON a `ErrRemoteTransient`/`ErrRemotePending`; un
  503 sullo stesso endpoint resta transitorio.

---

## P4 — Cancel wire rotto: DELETE vs POST /:id/cancel (#46)

### Problema (reale, trovato ispezionando entrambi i lati)
- Il produttore (`remotejob.Client.Cancel`) inviava
  `DELETE /api/v1/jobs/{id}`.
- Il Master **non ha nessuna route DELETE** su `/api/v1/jobs`: la superficie
  M2M (`internal/capabilities/jobs/m2m_module.go`) monta solo
  `POST /api/v1/jobs/:id/cancel` (scope `jobs.cancel`, ownership check in
  `M2MCancel`). Ogni cancel del produttore rimbalzava su 404 e il Master
  **non cancellava nulla** — mentre `CancelFinalJob` sembrava avere successo
  solo quando il job era già finito.

La propagazione Master→worker ESISTE già ed è sana: il worker osserva lo
stato `CancelRequested` via lease (`handler_workers.go` `GET /jobs/:id/
cancelled` + watcher `worker_execution.go`), quindi l'unico anello rotto
era il primo hop produttore→Master.

### Soluzione (implementata)
1. `Cancel` invia `POST /api/v1/jobs/:id/cancel` (route canonica).
2. Fallback **delimitato** su 404/405 verso la DELETE storica, per un Master
   più vecchio della route: owner #46, da rimuovere appena ogni Master
   serve la route (già su main). Nessun dual-path permanente.
3. La risposta di `cancelOnce` è tipata (`HTTPStatusError`) così il 409
   resta mappato a `ErrJobNotCancellable` e il 404 del fallback produce il
   messaggio "job not found" storico.
4. Test: route canonica usata (`TestCancelJobUsesTheM2MCancelRoute`),
   409→`ErrJobNotCancellable`, fallback DELETE su 404 della POST
   (`TestCancelJobFallsBackToLegacyDeleteWhenRouteMissing`), 204 accettato.

### Risoluzione completa del fallback (da fare dopo il deploy)
- Verificare sui log dei Master che nessun client chiami più DELETE;
- rimuovere `cancelLegacyDelete` e il ramo di fallback in un singolo commit,
  citando questo ticket come owner.

---

## P5 — Push bloccato: verify-format

### Problema
Il gate pre-push (`make verify-main`) ha fallito su `verify-format`:
`gofmt -l` segnalava 3 file — `framegate_test.go` (mio, mai gofmt-to prima
del commit), `subtitle_layout.go` e `facts.go` (della sessione concorrente
sullo stesso worktree).

### Soluzione completa
1. `gofmt -w` sui tre file (nessun cambiamento semantico).
2. Il mio file rientra nel mio commit; i due altrui vengono solo formatati
   nel working tree (il gate gira sull'albero intero) senza commitarli —
   la sessione proprietà li includerà nei suoi commit.
3. Prevenzione: il pre-commit gate locale gira solo sui pacchetti toccati e
   **non** include gofmt: aggiungere `gofmt -l` al pre-commit chain
   (proposta registrata, ~5 righe in `scripts/hooks/pre-commit`).

---

## P6 — Push bloccato: verify-no-secrets (2 findings)

### Problema
`scripts/ci/ci-no-secrets-audit.sh` (snapshot dei file tracciati + non
ignorati → `gitleaks detect --no-git`) segnalava 2 findings
`generic-api-key` su:
- `ops/jobs/piersilvio_berlusconi_20261218/submit.py:14`
- `ops/jobs/piersilvio_berlusconi_20261218_7rj/submit.py:14`

### Analisi (falsa positività provata)
La riga 14 è `KEY_PREFIX = "piersilvio-berlusconi-20261218"`: prefisso
deterministico di chiave di idempotenza, stessa classe già classificata per
garlasco/saggezza. Il TOKEN alla riga 13 legge l'env (`VELOX_ADMIN_TOKEN`),
non incorpora segreti.

### Soluzione completa
1. Aggiungere le due stringhe esatte all'allowlist `regexes` di
   `.gitleaks.toml` con commento di classificazione (convenzione BUILD-03
   del repo: stringa esatta + file:riga + motivazione). **Non** usare
   `.gitleaksignore`: lo script esclude quel file dallo snapshot, quindi
   le sue regole NON si applicherebbero alla scansione del gate.
2. Regola per-path in `paths` NON adatta qui: i file sono sorgente Python
   reale, meglio la stringa esatta così la regola resta viva.
3. Durante l'indagine è emerso anche `.env.bak-20261204` con token reali
   (`VELOX_ADMIN_TOKEN`, `VELOX_WORKER_TOKEN`,
   `VELOX_DELIVERY_HMAC_SECRET`, chiave publishing): al momento della
   scansione risultava nell'indice git ma **mai committato** (nessun
   `--diff-filter=A` in nessun ref). È ora untracked + ignorato
   (`*.env.*` in `.gitignore`), quindi fuori scope del gate.
   Azioni residue (ticket #8 P0): **ruotare** quei token quanto prima
   (sono comparsi in un indice locale; la history è pulita, ma il file è
   stato leggibile a ogni processo locale) e tenere `.env.bak*` fuori da
   qualsiasi `git add -f`.

---

## P7 — Worktree condiviso: sessione concorrente

### Problema
Durante i test è comparso due volte un build rotto non imputabile ai miei
file (`undefined: localizedRenderJoin`, `undefined: sort` in
`scene_ready_coordinator.go`): la sessione concorrente editava lo stesso
checkout. Su un retry immediato spariva.

### Procedura adottata (da tenere)
1. Mai commitare file non propri: `git add` esplicito per path.
2. Al fallimento di build, verificare se il file rotto è nel proprio diff;
   se non lo è, attendere e ritentare (la sessione proprietà sta
   mid-edit), non "riparare" file altrui a metà scrittura.
3. Il push resta l'unico punto di serializzazione: il gate pre-push gira
   sull'albero intero e fallisce se l'altro processo lascia drift —
   formattare ma non commitare (vedi P5) e riprovare.

---

## Stato gate e residui per i ticket GitHub

### Aggiornamento 18/12 pomeriggio — iterazione sui residui

- **Push RenderingGen completato**: `f0273bb` (inventory versionato) su origin/main.
- **Push PipelineGen**: il gate fallisce solo perché la sessione di lavoro
  parallela ha un file non ancora committato in `internal/app/wiring/`
  (43 file vs baseline 42 nel tree di lavoro; nel tree committato il
  conteggio è 42 = baseline). Retry loop attivo.
- **Fix di ammissione mappe ru (#45/#32)** (`5cf5b9ca2`): causa radice del
  fallimento `category_population: maps` su `ru` — il gate di grounding esigeva
  il toponimo intero nel testo, ma il russo declina (canonical "Рим", testo
  "в Риме"); ogni GPE russa era respinta come ungrounded. Ora
  `containsGroundedPlaceNameForLanguage` accetta per `ru` la forma obliqua
  (stesso set di suffissi del normalizzatore di query), con parola flessa
  intera e stelo verbatim; nessun'altra lingua cambia comportamento.
  Regression test `TestMultilangPlaceGroundingRegression`.
- **Audit storia Git per #8 P0** (`gitleaks --all`, 8.279 commit): bersaglio
  reale = `google-accounting/` (chiavi GCP in dump HTML, 3 commit maggio 2026,
  directory rimossa dal tree ma viva in history); piano di purge documentato
  su #8 in attesa di conferma (riscrittura irreversibile su repo condiviso).
- **Stato P0 #45/#46 verificato su codice**: selezione sorgente sottotitoli,
  handoff VRAM, stoplist pl/de, age fact non-fatale — tutti implementati
  (commento su #45 con la tabella delle evidenze).

Nota push (aggiornata): il push di PipelineGen è stato interrotto su
richiesta esplicita dell'utente (“non mi interessa che pushiamo per ora”);
i commit locali restano pronti (`a850db3d9`, `c63c85f78`, fixture). Il
gate `verify-main` era verde sui controlli falliti in precedenza
(format e gitleaks ripassati); alla ripresa basterà rieseguire il push.

- Commit: `a850db3d9` (contract+tupla+fixture+cancel), `c63c85f78`
  (gitleaks+gofmt).
- Test verdi: `renderinggen`, `remotejob`, `framegate`,
  `app/modules/script`, `app/wiring` (tutti `-count=1`).
- Push: in corso con gate completo; esito da registrare nel commento dei
  ticket #47/#46 insieme ai residui blocked:
  - endpoint Master che EMETTE l'inventory versionato (design condiviso
    con PipelineGen, P0 di #47);
  - Chronon3d deploy `ed8ccdb7b` (#45);
  - PipelineGen #144 (stale lease) per parte del passo 4 di #47;
  - rotazione token di `.env.bak-20261204` (#8 P0).
