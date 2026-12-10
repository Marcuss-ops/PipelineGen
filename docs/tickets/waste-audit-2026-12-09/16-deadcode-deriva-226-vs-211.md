# 16 — Deriva deadcode 226 vs 211: attribuzione, sweep e ratchet per simbolo

**Priorità:** P1 (gate fail-closed rosso; la baseline non è attribuibile)
**Stato:** RISOLTO NEL WORKING TREE (2026-12-10) — `make verify-deadcode` verde a 211 con baseline per simbolo; residuo: commit
**Misura:** 2026-12-09, HEAD `8decb87ba`, `make verify-deadcode` →
`226 unreachable production functions (max 211)`, exit 1
**Ambito:** `refactored/` (PipelineGen). Nessuna dipendenza dal Master, dal
worker o da host esterni.
**Ticket padre:** [13](13-complexity-and-dead-code.md) §3.2 (wrapper senza
chiamanti). Questo ticket è la parte **eseguibile** di quella voce.

---

## 0. Sintesi

La guardia misura **226** funzioni irraggiungibili e ne ammette **211**. Non è
una deriva diffusa: rispetto al commit che ha fissato `MAX=211` ci sono
**15 funzioni nuove** e **1 funzione vecchia sparita**. Le 15 sono state
identificate una per una e classificate:

| Classe | Numero | Azione | Effetto sul conteggio |
|---|---|---|---|
| Seam di test esportati o wrapper morti | 11 | cancellare e riscrivere il test sul simbolo reale | −11 |
| Blocco post-segmenti superato dal flusso canonico | 2 | cancellare (con il tipo e gli import) | −2 |
| Riparazione 311 non cablata | 2 | cablare nel runner delle migrazioni | −2 |
| **Totale** | **15** | | **226 → 211** |

Il conto torna esattamente: `226 − 15 = 211`, e `211` è anche il valore
congelato. Il sweep però non basta: la guardia confronta **solo un numero**.
Se domani si cancella una funzione e se ne aggiunge un'altra, il totale resta
fermo e il gate passa. La seconda parte del ticket sostituisce il numero con un
**inventario congelato per simbolo**, così ogni nuova voce è nominata.

---

## 1. Evidenza della misura

Comando eseguito sul tree corrente:

```bash
cd refactored
make verify-deadcode
```

Output:

```text
dead-code guard: 226 unreachable production functions (max 211)
❌ dead-code regression: 226 > 211
The first 20 new offenders:
...
Error 141
```

L'`Error 141` finale è il `SIGPIPE` di `head -20` nel ramo di errore dello
script: non è un secondo guasto, ma va eliminato perché nasconde l'exit code
reale. La lista completa non viene stampata.

Nota sul tree: al momento della misura `git status --porcelain` contava 69 file
modificati da un'altra sessione. **Nessuno dei file di produzione di questo ticket
né il test 311 è modificato**:

```bash
cd refactored
git status --porcelain -- \
  internal/capabilities/animreg/vulkan_capabilities.go \
  internal/capabilities/cliprender/sound_effect.go \
  internal/capabilities/scripts/finaljob/final_job_compiled_plan.go \
  internal/capabilities/scripts/finaljob/final_job_payload_builder.go \
  internal/capabilities/scripts/payloadcheck/stock_bindings.go \
  internal/capabilities/scripts/vidrush/entity_image_resolver.go \
  internal/kernel/asset/detail/subtitle_source.go \
  internal/kernel/media/certified_video_identity.go \
  internal/platform/media/finaljob/segment_prepare.go \
  internal/platform/media/toolchain/toolchain.go \
  internal/platform/proclock/lock.go \
  internal/platform/sqlite/stocksourcecache/schema_repair.go \
  internal/platform/sqlite/migrations_311_stock_source_repair_test.go \
  internal/platform/veloxsocial/client.go
# output: vuoto
```

Il conteggio è inoltre identico a quello della run `verify-full` su
`eee8970da` (226), quindi la misura è stabile e attribuibile. I numeri di riga
possono scorrere con il lavoro concorrente: nell'inventario il simbolo è
l'identità, la riga è solo un'indicazione.

---

## 2. Perché 226 > 211 e perché il conto non è attribuibile

### 2.1 La baseline ricostruita

Il valore `MAX=211` è stato introdotto dal commit `e93e4c239`
(2026-12-05 13:07:54 +0000, "Land the in-flight media, ingest and pipeline
work plus the gate plumbing it needs"). Per ricostruire la lista di allora
senza toccare il working tree:

```bash
cd refactored
rm -rf /var/tmp/dc-baseline && mkdir -p /var/tmp/dc-baseline
git archive e93e4c239 | tar -x -C /var/tmp/dc-baseline
cd /var/tmp/dc-baseline
mapfile -t P < <(go list ./... | grep -vE '/(pgtest|sqltest|testsupport|mutationprobe)$')
"$(go env GOPATH)/bin/deadcode" -test=false "${P[@]}" > /var/tmp/deadcode-baseline.txt
grep -c 'unreachable func' /var/tmp/deadcode-baseline.txt
```

Esito reale: **212**, non 211. Il commento dello script dice che "the wave's
sweeps ... bring it to 211"; la misura del commit che ha fissato il valore è
quindi già **una unità sopra** il valore stesso. Non sappiamo se il sweep sia
arrivato dopo la misura o se il numero sia stato scritto a mano; sappiamo che
la baseline congelata non corrisponde al proprio commit.

### 2.2 La differenza esatta

Confronto normalizzato per `file<TAB>simbolo` (la riga non conta):

```text
base = 212
now  = 226
+15 nuove
−1 sparita: internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go
            containsMetaCommentary
```

Le 15 nuove sono elencate al §3. Il conto è:

```text
212 (misurato al commit della baseline)
+15 (nuove)
− 1 (containsMetaCommentary, sweep successivo)
= 226
```

Rispetto a `MAX=211` la deriva è di **15**, non di 14: la baseline era già
corta di uno. Con il sweep delle 15 si arriva a **211**, che è il primo valore
in cui `MAX` e misura coincidono.

### 2.3 Il difetto strutturale

`check-deadcode-baseline.sh` conserva **un intero**, non un elenco. Le
conseguenze:

1. non può dire quali funzioni sono nuove: il ramo di errore stampa le prime
   20 voci della lista complessiva, non le 15 in deroga;
2. due variazioni opposte (una cancellazione e un'aggiunta) mantengono il
   totale e superano il gate;
3. la storia nel commento (229 → 219 → 214 → 211) è documentazione, non una
   baseline: non è verificabile con un comando.

Il §4.1 chiude questo punto con un file di baseline per simbolo.

---

## 3. Inventario delle 15 funzioni

Legenda azione:

- **DEL** — cancellare il simbolo e riscrivere il test sul simbolo di
  produzione che già copre il comportamento;
- **DEL+** — cancellare il simbolo, il tipo ausiliario e gli import rimasti
  senza uso;
- **WIRE** — la funzione non è morta per intenzione: manca il chiamante. Va
  cablata, non cancellata.

| # | Simbolo | File:riga | Perché è conteggiato | Azione |
|---|---|---|---|---|
| 1 | `VulkanSupported` | `internal/capabilities/animreg/vulkan_capabilities.go:56` | chiamato solo da `vulkan_capabilities_test.go:8`; la produzione usa `FilterVulkanSupported` (`internal/capabilities/script/handler_preflight_motion.go:50`) | DEL |
| 2 | `IndexedSoundEffectPool` | `internal/capabilities/cliprender/sound_effect.go:40` | accessor esportato "for tests and documentation"; unico uso in `sound_effect_test.go:84` | DEL |
| 3 | `finalJobAppendBaseSegments` | `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:525` | wrapper di `finalJobAppendBaseSegmentsWithPhysical(..., nil)`; la produzione chiama direttamente `WithPhysical` (`:480`, `:512`) | DEL |
| 4 | `(*finalJobSceneBuilder).resolvePostSegmentClips` | `internal/capabilities/scripts/finaljob/final_job_payload_builder.go:129` | residuo del vecchio flusso post-segmenti; nessun call site | DEL+ |
| 5 | `(*finalJobSceneBuilder).appendPostSegmentClips` | `internal/capabilities/scripts/finaljob/final_job_payload_builder.go:191` | come sopra; il flusso corrente passa da `appendSegments` → `appendFixedSegment` sulla timeline canonica | DEL+ |
| 6 | `StockBindingErrors` | `internal/capabilities/scripts/payloadcheck/stock_bindings.go:24` | wrapper esportato; `SubmissionErrors` chiama già `stockBindingErrors(item, ref)` (`payloadcheck.go:79`) | DEL |
| 7 | `isTrustedEncyclopediaImageCandidate` | `internal/capabilities/scripts/vidrush/entity_image_resolver.go:534` | helper non esportato usato solo da `entity_image_catalog_identity_test.go:72,80,84`; la produzione usa `personImageSourceIdentityFailure` (`entity_image_filter.go:105`) | DEL |
| 8 | `UsableSubtitleSourceInWindow` | `internal/kernel/asset/detail/subtitle_source.go:139` | composizione usata solo dal test `subtitle_source_test.go:83,86,89`; preflight e render compongono già `UsableSubtitleSource` + `UsableCuesWithinWindow` (ticket `audit-2026-12-09-strutturale/01` §3.3) | DEL |
| 9 | `CertifiedVideoBitstreamIdentities` | `internal/kernel/media/certified_video_identity.go:45` | accessor di copia usato solo da `avc_extradata_test.go:30`, stesso package `media` | DEL |
| 10 | `finalJobSourceShortfall` | `internal/platform/media/finaljob/segment_prepare.go:579` | zero riferimenti Go (definizione inclusa) | DEL |
| 11 | `SetCurrentForTest` | `internal/platform/media/toolchain/toolchain.go:204` | zero chiamanti; il commento dice "exported only because transport tests live in another package", ma nessun test lo usa | DEL |
| 12 | `(*proclock.Lock).Path` | `internal/platform/proclock/lock.go:69` | zero chiamanti; `cmd/server/main.go:102` conserva già `lockPath` | DEL |
| 13 | `RepairStockSourceCacheSchema` | `internal/platform/sqlite/stocksourcecache/schema_repair.go:19` | chiamata **solo** da `migrations_311_stock_source_repair_test.go:31,185`; il runner applica il SQL di 311 ma non esegue mai il backfill Go | **WIRE** |
| 14 | `stockSourceColumns` | `internal/platform/sqlite/stocksourcecache/schema_repair.go:66` | helper di #13; diventa raggiungibile quando #13 è cablata | WIRE (con #13) |
| 15 | `IsHTTPStatus` | `internal/platform/veloxsocial/client.go:287` | chiamato solo da `client_test.go:282`; la produzione classifica `*HTTPError` direttamente (`client.go:46-58`) | DEL |

### 3.1 Perché 11 seam di test sono in un file di produzione

`deadcode -test=false` ignora gli archi dai test. Una funzione usata **solo**
da `_test.go` è quindi "irraggiungibile" per definizione. Non è un falso
positivo dello strumento: è il segnale che il seam vive nel file sbagliato.
Tutti e 11 i casi sono sotto `internal/`, quindi nessun modulo esterno può
importarli (regola Go su `internal/`): la cancellazione non rompe consumer
fuori dal repository.

La riscrittura dei test usa il simbolo che la produzione usa già:

| Simbolo | Test da aggiornare | Sostituzione |
|---|---|---|
| `VulkanSupported` | `vulkan_capabilities_test.go:8` | `VulkanUnsupported(motion)` oppure `FilterVulkanSupported` |
| `IndexedSoundEffectPool` | `sound_effect_test.go:84` | `indexedSoundEffectPool` (il test è `package cliprender`) |
| `finalJobAppendBaseSegments` | `final_job_stock_frame_contract_test.go:24,59,101,139,164,196`; `final_job_clip_tail_test.go:21` | `finalJobAppendBaseSegmentsWithPhysical(..., nil)` |
| `StockBindingErrors` | nessun test diretto | `SubmissionErrors` (già testata) resta l'ingresso |
| `isTrustedEncyclopediaImageCandidate` | `entity_image_catalog_identity_test.go:72,80,84` | `personImageSourceIdentityFailure` + `evaluatePersonImageCandidate` (la produzione) |
| `UsableSubtitleSourceInWindow` | `subtitle_source_test.go:83,86,89` | `UsableSubtitleSource(...) && UsableCuesWithinWindow(...)` |
| `CertifiedVideoBitstreamIdentities` | `avc_extradata_test.go:30` | `certifiedVideoIdentities[:]` (il test è `package media`) |
| `IsHTTPStatus` | `client_test.go:282` | `errors.As(err, &httpErr)` e confronto `StatusCode` |

### 3.2 Il blocco post-segmenti

`resolvePostSegmentClips` e `appendPostSegmentClips` sono il vecchio percorso
che risolveva le code direttamente dal payload e le appendeva come scene
remote. Il flusso corrente (`appendSegments`) riconosce le scene audio
`post_segments` sulla timeline canonica e le rende con `appendFixedSegment`;
le due funzioni non hanno più chiamanti.

La cancellazione comprende:

- `type finalJobPostClip` (`final_job_payload_builder.go:118`);
- gli import `sort` e `mediadomain` (`internal/kernel/media`), usati solo da
  questo blocco;
- nessun campo del builder: `stockBoundWindowsMS`, `remoteScenes` e
  `runtimeAssets` restano usati dal percorso vivo.

Verifica prima della cancellazione:

```bash
cd refactored
rg -n 'finalJobPostClip|resolvePostSegmentClips|appendPostSegmentClips' \
  internal --glob '*.go'
# devono comparire solo le definizioni, non i call site
```

### 3.3 La riparazione 311 non è cablata

Questo è l'unico caso in cui "deadcode" segnala un **difetto reale**, non un
seam:

- `migrations/sqlite/311_cache_stock_source_schema_repair.sql` esegue solo
  `ALTER TABLE stock_source_cache ADD COLUMN content_sha256 ...`;
- il backfill da `file_hash` / `legacy_file_md5` e la pulizia dei valori non
  canonici sono in `RepairStockSourceCacheSchema`, che il commento del file
  SQL dichiara esplicitamente come parte della migrazione;
- il runner (`internal/platform/sqlite/migrations.go`, `migrateAll`) non ha
  hook Go: applica il SQL, registra il ledger e passa oltre;
- il test `migrations_311_stock_source_repair_test.go` chiama la funzione
  **a mano** dopo `RunMigrationsOnDB`, quindi è verde mentre la produzione non
  esegue mai il backfill.

Effetto in produzione: la colonna esiste, ma le righe con `file_hash` o
`legacy_file_md5` restano con `content_sha256=''` e vengono invalidate al primo
uso invece di essere recuperate. Non è un crash, è lavoro di riparazione perso
in silenzio.

Wiring raccomandato (dettagli al §4.5): chiamare la riparazione alla fine di
`migrateAll` quando `targetDB == "cache"`, ogni volta, non solo quando 311 è
nuova. La funzione è idempotente e così copre anche i database in cui 311 è
già nel ledger. In alternativa, un hook per versione dentro `applyMigration`;
il boot-time è più semplice e ripara anche i DB già migrati.

---

## 4. Piano di sweep

### 4.0 Precondizioni

1. Eseguire il sweep su un tree in cui `git status --porcelain` contiene solo
   i file del sweep. I 15 file sono oggi puliti (§1), quindi si può iniziare
   subito; non toccare i file dell'altra sessione.
2. Il binario `deadcode` deve essere raggiungibile come fa la guardia:
   `command -v deadcode` oppure `$(go env GOPATH)/bin/deadcode`. Su questa
   macchina `GOPATH=/home/pierone/go-work` e il binario è lì.
3. Un commit per fase; niente `MAX` alzato, niente allowlist silenziosa.

### 4.1 Fase 0 — baseline per simbolo (chiude il difetto strutturale)

Aggiungere `scripts/ci/deadcode-baseline.txt` con una riga per voce:

```text
internal/capabilities/animreg/vulkan_capabilities.go	VulkanSupported
internal/capabilities/cliprender/sound_effect.go	IndexedSoundEffectPool
...
```

Formato: path relativo alla root + TAB + nome restituito da
`unreachable func:`. Il path disambigua i simboli omonimi in package diversi.
Le righe sono ordinate con `LC_ALL=C sort`.

Modifiche a `scripts/ci/check-deadcode-baseline.sh`:

- `DEADCODE_BASELINE_WRITE=1` rigenera il file dalla misura corrente
  (solo dopo uno sweep deliberato, come `cyclo-budget -write`);
- la modalità normale calcola l'insieme corrente e lo confronta con il file:
  - `comm -13 baseline current` → **nuove** voci: stampare ognuna con
    `new dead-code offender: <file> <simbolo>` e fallire;
  - `comm -23 baseline current` → voci sparite: stamparle e **fallire**
    chiedendo di aggiornare il file nello stesso commit (altrimenti il file
    deriva dal codice);
  - il conteggio resta come diagnostica, ma l'autorità è l'insieme;
- massimo 20 righe di output, senza `head` nel ramo di errore (il `SIGPIPE`
  `Error 141` va eliminato usando `sed -n '1,20p'` o un contatore nel loop);
- `MAX` può restare come asserzione di coerenza (`wc -l` del file), ma non è
  più l'unico guardiano.

Questo file è la baseline che oggi manca: 211 righe, non un numero.

### 4.2 Fase 1 — cancellare il blocco post-segmenti (#4, #5)

File: `internal/capabilities/scripts/finaljob/final_job_payload_builder.go`.

1. cancellare `type finalJobPostClip`, `resolvePostSegmentClips`,
   `appendPostSegmentClips`;
2. rimuovere gli import `sort` e `mediadomain` se non più usati
   (`goimports`/`go build` lo dicono subito);
3. `rg` di controllo: nessun riferimento residuo;
4. verifiche:
   ```bash
   cd refactored
   go build ./internal/capabilities/scripts/finaljob/
   go test ./internal/capabilities/scripts/finaljob/ -count=1
   ```

Nessun cambio di comportamento: il percorso vivo è `appendSegments` →
`appendFixedSegment`, coperto dai test esistenti delle code.

### 4.3 Fase 2 — cancellare i seam di test (#1, #2, #3, #6, #7, #8, #9, #15)

Un commit per package, così un test rotto è attribuibile:

| Package | Simboli | Test da riscrivere |
|---|---|---|
| `animreg` | `VulkanSupported` | `vulkan_capabilities_test.go` |
| `cliprender` | `IndexedSoundEffectPool` | `sound_effect_test.go` |
| `finaljob` | `finalJobAppendBaseSegments` | `final_job_stock_frame_contract_test.go`, `final_job_clip_tail_test.go` |
| `payloadcheck` | `StockBindingErrors` | nessuno: `SubmissionErrors` resta l'ingresso |
| `vidrush` | `isTrustedEncyclopediaImageCandidate` | `entity_image_catalog_identity_test.go` |
| `detail` | `UsableSubtitleSourceInWindow` | `subtitle_source_test.go` |
| `media` | `CertifiedVideoBitstreamIdentities` | `avc_extradata_test.go` |
| `veloxsocial` | `IsHTTPStatus` | `client_test.go` |

Regola: il test deve continuare a pinzare lo **stesso comportamento**, non
semplicemente smettere di compilare. Per `StockBindingErrors` la copertura è
già in `SubmissionErrors`; per gli altri la sostituzione è nella tabella §3.1.

Verifica per ogni package:

```bash
go test ./internal/capabilities/animreg/ ./internal/capabilities/cliprender/ \
        ./internal/capabilities/scripts/finaljob/ \
        ./internal/capabilities/scripts/payloadcheck/ \
        ./internal/capabilities/scripts/vidrush/ \
        ./internal/kernel/asset/detail/ ./internal/kernel/media/ \
        ./internal/platform/veloxsocial/ -count=1
```

### 4.4 Fase 3 — cancellare gli helper senza chiamanti (#10, #11, #12)

- `finalJobSourceShortfall` (`segment_prepare.go:579`): zero riferimenti;
- `SetCurrentForTest` (`toolchain.go:204`): zero riferimenti; se un test di
  health avrà bisogno di uno snapshot, lo aggiungerà nel proprio package;
- `(*Lock).Path` (`lock.go:69`): zero riferimenti; `lockPath` è già nella
  `main`.

Verifica:

```bash
go build ./internal/platform/media/finaljob/ \
         ./internal/platform/media/toolchain/ \
         ./internal/platform/proclock/
go test ./internal/platform/media/finaljob/ \
        ./internal/platform/media/toolchain/ \
        ./internal/platform/proclock/ -count=1
```

### 4.5 Fase 4 — cablare la riparazione 311 (#13, #14)

File coinvolti:

- `internal/platform/sqlite/migrations.go` (`migrateAll`);
- `internal/platform/sqlite/migrations_apply.go` (solo se si sceglie l'hook
  per versione);
- `internal/platform/sqlite/stocksourcecache/schema_repair.go`;
- `internal/platform/sqlite/migrations_311_stock_source_repair_test.go`.

Opzione raccomandata — riparazione alla fine di `migrateAll`:

```go
// dopo il loop delle migrazioni, prima di verifyDeclaredTables
if targetDB == "cache" {
    if err := stocksourcecache.RepairStockSourceCacheSchema(ctx, db); err != nil {
        return fmt.Errorf("storage: repair stock_source_cache after migrations: %w", err)
    }
}
```

Serve:

1. un `context.Context` in `migrateAll` (oggi non ne ha): aggiungerlo come
   parametro interno e passare `context.Background()` dai due entry point
   `RunMigrations`/`RunMigrationsOnDB`, così la firma pubblica non cambia;
2. allargare la firma di `RepairStockSourceCacheSchema` da `*sql.DB` a una
   piccola interfaccia con `QueryContext`/`ExecContext` (la usano sia `*sql.DB`
   sia `*sql.Tx`), oppure passare `*sql.DB` e accettare che `migrateAll` riceva
   `queryable` — in tal caso aggiungere i metodi context a `queryable`;
3. verificare l'assenza di ciclo import: `stocksourcecache` **non** importa
   `internal/platform/sqlite` (controllato), quindi `sqlite` può importarlo.

Perché a ogni run e non solo su 311: i database che hanno già 311 nel ledger
non rieseguono il file, ma hanno ancora bisogno del backfill. La funzione è
idempotente, quindi il costo è un `PRAGMA table_info` e due `UPDATE` per
migrazione del piano cache. In caso di errore, fallire il comando di
migrazione: un backfill fallito non deve passare inosservato.

Test da cambiare:

- `migrations_311_stock_source_repair_test.go`: togliere la chiamata manuale
  a `RepairStockSourceCacheSchema` dal helper `runStockSourceRepair`; il test
  deve provare che **`RunMigrationsOnDB` da solo** produce il backfill;
- aggiungere il caso "311 già nel ledger": applicare 311, poi ricreare il DB
  con la colonna e un valore legacy, rieseguire le migrazioni (311 è
  skip) e verificare che il backfill avvenga comunque;
- mantenere i tre casi di era (`file_hash`, `legacy_file_md5`,
  `content_sha256`).

Verifica:

```bash
go test ./internal/platform/sqlite/ -run 'Test.*311|TestStockSource' -count=1
go test ./internal/platform/sqlite/stocksourcecache/ -count=1
```

### 4.6 Fase 5 — misura e re-baseline

```bash
cd refactored
make verify-deadcode
```

Atteso:

```text
dead-code guard: 211 unreachable production functions (max 211)
✅ dead-code guard passed
```

Se il numero è **maggiore** di 211, non alzare `MAX`: usare il diff per
simbolo della Fase 0 e correggere la voce rimasta. Se è **minore**, abbassare
`MAX` al valore misurato e rigenerare `deadcode-baseline.txt` nello stesso
commit (la policy è: solo verso il basso).

### 4.7 Fase 6 (opzionale) — un gradino in più

Con l'inventario congelato, scegliere 2–3 voci **preesistenti** sicure e
rimuoverle in un commit separato, per portare `MAX` sotto 211. Candidati da
valutare, non da cancellare alla cieca:

- `cmd/admin/internal/cli/helpers.go:25 ResolveDBPath`
- `internal/capabilities/images/resolver_localpath.go:5 LocalPathFor`
- `internal/capabilities/images/ingest/localpath.go:9 LocalPathFor`

Ognuno richiede la stessa prova degli altri: `rg` dei call site (inclusi test
e altri moduli), build, test del package. Se un candidato è un seam di test,
si applica la regola della Fase 2. Questo passo è separato perché il suo
obiettivo è il ratchet, non la chiusura della deriva.

---

## 4-bis. Chiusura (2026-12-10)

Sweep eseguito e verificato:

| Voce | Esito |
|---|---|
| 11 seam di test | cancellati; i test usano `VulkanUnsupported`, `indexedSoundEffectPool`, `finalJobAppendBaseSegmentsWithPhysical(..., nil)`, `UsableSubtitleSource` + `UsableCuesWithinWindow`, `certifiedVideoIdentities[:]`, `errors.As` su `*HTTPError` |
| 2 funzioni del blocco post-segmenti | cancellate con `finalJobPostClip` e gli import `sort`/`mediadomain` |
| Riparazione 311 | cablata in `migrateAll` per `targetDB == "cache"`; `queryable` espone i metodi context; il test non chiama più la funzione a mano |
| Baseline | `scripts/ci/deadcode-baseline.txt`, 211 righe `path<TAB>simbolo`; lo script fallisce su voci nuove **e** su voci sparite, senza `head` nel ramo di errore |
| Misura | `make verify-deadcode` → `dead-code guard: 211 unreachable production functions, all in the frozen baseline (max 211)` + `✅` |
| Test toccati | `animreg`, `cliprender`, `detail`, `payloadcheck`, `vidrush`, `veloxsocial`, `proclock`, `toolchain`, `finaljob` (x2), `sqlite` 311 → tutti `ok` |

Residuo unico: il commit della wave (il working tree è condiviso con un'altra sessione).

## 5. Criteri di accettazione

| # | Criterio | Verifica | Atteso |
|---|---|---|---|
| 1 | La guardia è verde | `make verify-deadcode` | `211 ... (max 211)`, exit 0 |
| 2 | Nessuna nuova voce fuori baseline | diff per simbolo della Fase 0 | insieme vuoto |
| 3 | Il conteggio non è aumentato | output della guardia | ≤ 211 |
| 4 | `MAX` non è stato alzato | `git diff scripts/ci/check-deadcode-baseline.sh` | nessun `+MAX=2xx` |
| 5 | Ogni simbolo cancellato non ha riferimenti | `rg -n '<simbolo>' internal --glob '*.go'` | solo storia/documentazione |
| 6 | I test sostitutivi passano | `go test` dei package del §4.3 | PASS |
| 7 | La riparazione 311 passa dal runner | test del §4.5 senza chiamata manuale | PASS |
| 8 | Il backfill copre le tre ere | test 311 | PASS |
| 9 | Build e vet dei package toccati | `go build` + `go vet` | exit 0 |
| 10 | Il tree del sweep è attribuibile | `git status --porcelain` | solo file del ticket |

---

## 6. Rischi e rollback

| Rischio | Mitigazione |
|---|---|
| Un seam di test cancellato era usato da un branch non ancora mergiato | `rg` su tutto `internal/` prima del commit; se un branch lo usa, il simbolo smette di essere morto e la voce sparisce da sola dalla baseline |
| `UsableSubtitleSourceInWindow` serve a un ticket aperto (`audit-2026-12-09-strutturale/01`) | la produzione usa già `UsableCuesWithinWindow`; il ticket 01 è RISOLTO e il test resta composto dalle due funzioni. Se un caller futuro lo reintroduce, si riapre la voce, non si tiene codice morto "per sicurezza" |
| `StockBindingErrors` è citata come usata da `SubmissionErrors` | la chiamata reale è alla funzione minuscola `stockBindingErrors`; correggere il riferimento nel ticket `produzioni-20261206/02` e cancellare solo il wrapper esportato |
| La cancellazione del blocco post-segmenti toglie un comportamento | il percorso vivo è `appendSegments` → `appendFixedSegment`; i test delle code restano verdi. Commit separato per un revert chirurgico |
| Il wiring 311 cambia il comportamento su DB esistenti | la riparazione è idempotente e coperta dai tre casi di era; il test "311 già nel ledger" prova il caso reale. In caso di errore il comando di migrazione fallisce, non prosegue |
| L'altra sessione modifica gli stessi file | i 15 file sono puliti oggi; prima di ogni commit, `git status --porcelain -- <file>` deve essere vuoto. Se cambia, fermarsi e coordinare |
| Il numero di riga cambia | l'inventario usa `file<TAB>simbolo`, non la riga; la baseline per simbolo è resistente agli spostamenti |

Rollback: un commit per fase. In caso di regressione, `git revert` del solo
commit della fase; la baseline per simbolo rende immediatamente visibile quale
voce è tornata.

---

## 7. Comandi di verifica (copia-incolla)

Riproduzione della misura:

```bash
cd refactored
make verify-deadcode
```

Lista completa e filtrata sui file tracciati:

```bash
cd refactored
mapfile -t P < <(go list ./... | grep -vE '/(pgtest|sqltest|testsupport|mutationprobe)$')
"$(go env GOPATH)/bin/deadcode" -test=false "${P[@]}" > /var/tmp/deadcode-now.txt
grep -c 'unreachable func' /var/tmp/deadcode-now.txt

awk 'NR==FNR { tracked[$0]=1; next }
     /unreachable func/ { p=$0; sub(/:.*/, "", p); if (p in tracked) print }' \
  <(git ls-files -- '*.go') /var/tmp/deadcode-now.txt | wc -l
```

Diff contro la baseline ricostruita:

```bash
cd refactored
norm() { sed -E 's|^/var/tmp/dc-baseline/||; s|^.*/refactored/||; s|:[0-9]+:[0-9]+: unreachable func: |\t|' "$1" | LC_ALL=C sort; }
norm /var/tmp/deadcode-baseline.txt > /var/tmp/dc-base.norm
norm /var/tmp/deadcode-now.txt      > /var/tmp/dc-now.norm
echo '--- nuove ---'; comm -13 /var/tmp/dc-base.norm /var/tmp/dc-now.norm
echo '--- sparite ---'; comm -23 /var/tmp/dc-base.norm /var/tmp/dc-now.norm
```

Verifica finale dei package toccati:

```bash
cd refactored
go build ./internal/... ./cmd/...
go vet ./internal/capabilities/animreg/ ./internal/capabilities/cliprender/ \
        ./internal/capabilities/scripts/finaljob/ \
        ./internal/capabilities/scripts/payloadcheck/ \
        ./internal/capabilities/scripts/vidrush/ \
        ./internal/kernel/asset/detail/ ./internal/kernel/media/ \
        ./internal/platform/media/finaljob/ \
        ./internal/platform/media/toolchain/ \
        ./internal/platform/proclock/ \
        ./internal/platform/sqlite/... \
        ./internal/platform/veloxsocial/
```

---

## 8. Dipendenze e proprietà

| Voce | Stato |
|---|---|
| Ticket 13 (complessità e dead code) | questo ticket è la sua parte eseguibile; aggiornare il link in §3.2 |
| Ticket 14 (metodologia HEAD vs worktree) | la ricostruzione della baseline usa lo stesso principio: dichiarare commit e comando |
| `audit-2026-12-09-strutturale/01` (finestra sottotitoli) | RISOLTO; la produzione usa `UsableCuesWithinWindow`, non il wrapper |
| `produzioni-20261206/02` (stock binding) | la validazione passa da `stockBindingErrors`; correggere il riferimento al wrapper |
| Master / worker / host | nessuna dipendenza: tutto locale |
| Ticket 03 / 08 | nessun overlap di file; non aspettare le loro demolizioni per questo sweep |

---

## 9. Cosa non fare

- **Non alzare `MAX` a 226.** La policy dello script è esplicita: può solo
  scendere, e un rosso si chiude con uno sweep o con un ticket che possiede un
  nuovo numero, non con un `+MAX`.
- **Non aggiungere una allowlist generica.** Se un simbolo deve restare (per
  esempio un'API esportata con consumer esterni), va messo nell'inventario con
  owner e motivo, e **conta** nel totale. Nessuna esclusione silenziosa.
- **Non cancellare `UsableCuesWithinWindow`, `UsableSubtitleSource`,
  `personImageSourceIdentityFailure`, `SubmissionErrors` o
  `FilterVulkanSupported`**: sono i simboli di produzione che i test devono
  usare al posto dei wrapper.
- **Non cancellare `RepairStockSourceCacheSchema`** senza sostituire il
  backfill: sarebbe la correzione peggiore, perché il test resterebbe verde e
  la produzione perderebbe la riparazione.
- **Non toccare i file dell'altra sessione.** I 15 file di questo ticket sono
  puliti; il sweep non deve includere `git add -A`.

---

## Appendice A — Le 15 righe misurate

```text
internal/capabilities/animreg/vulkan_capabilities.go:56:6: unreachable func: VulkanSupported
internal/capabilities/cliprender/sound_effect.go:40:6: unreachable func: IndexedSoundEffectPool
internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:525:6: unreachable func: finalJobAppendBaseSegments
internal/capabilities/scripts/finaljob/final_job_payload_builder.go:129:32: unreachable func: finalJobSceneBuilder.resolvePostSegmentClips
internal/capabilities/scripts/finaljob/final_job_payload_builder.go:191:32: unreachable func: finalJobSceneBuilder.appendPostSegmentClips
internal/capabilities/scripts/payloadcheck/stock_bindings.go:24:6: unreachable func: StockBindingErrors
internal/capabilities/scripts/vidrush/entity_image_resolver.go:534:6: unreachable func: isTrustedEncyclopediaImageCandidate
internal/kernel/asset/detail/subtitle_source.go:139:6: unreachable func: UsableSubtitleSourceInWindow
internal/kernel/media/certified_video_identity.go:45:6: unreachable func: CertifiedVideoBitstreamIdentities
internal/platform/media/finaljob/segment_prepare.go:579:6: unreachable func: finalJobSourceShortfall
internal/platform/media/toolchain/toolchain.go:204:6: unreachable func: SetCurrentForTest
internal/platform/proclock/lock.go:69:16: unreachable func: Lock.Path
internal/platform/sqlite/stocksourcecache/schema_repair.go:19:6: unreachable func: RepairStockSourceCacheSchema
internal/platform/sqlite/stocksourcecache/schema_repair.go:66:6: unreachable func: stockSourceColumns
internal/platform/veloxsocial/client.go:287:6: unreachable func: IsHTTPStatus
```

## Appendice B — Conto della deriva

```text
misura al commit e93e4c239 (MAX=211): 212
nuove rispetto a quella baseline:      +15
sparite rispetto a quella baseline:     −1  (containsMetaCommentary)
misura corrente:                       226
sweep delle 15:                        −15
misura attesa:                         211
```

`211` è il primo valore in cui la misura coincide con `MAX`. La Fase 6 è
l'unico modo per scendere sotto e trasformare il pareggio in un ratchet reale.
