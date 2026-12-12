
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 01 — Preflight che blocca ogni payload senza plate: `BACKGROUND_PLATE_UNAVAILABLE`

**Stato:** CHIUSO (verificato in live)
**Priorità:** P0 (blocca 12/12 job del benchmark, e ogni nuovo progetto)
**Componente:** `internal/app/wiring/scriptpreflight/background_gate.go`, `internal/app/wiring/wire_script.go`, `internal/capabilities/script/handler_preflight.go`, `internal/capabilities/mediaregistry/editorial_backgrounds.go`
**Riferimento:** `refactored` @ `059cb69aa`, server locale `:8000` healthy
**Corpus:** `docs/tickets/semantic-benchmark-20261212/corpus/`

## 1. Sintomo

Nessuno dei 12 payload del benchmark arriva al submit. Il preflight risponde `ok:false`
con lo stesso errore su tutti i casi:

```
01-totti-it: BACKGROUND_PLATE_UNAVAILABLE: drive-background-06:
Drive metadata: get Drive metadata for 1bwq06sbP845PQB4t59pPoAJSZ3vs-ej2:
googleapi: Error 404: File not found: 1bwq06sbP845PQB4t59pPoAJSZ3vs-ej2., notFound
```

Il payload **non nomina nessun plate**: la scelta è della policy (`mode` vuoto). Il job
viene rifiutato per un asset che nessuno ha chiesto.

## 2. Riproduzione

```bash
cd refactored
for f in docs/tickets/semantic-benchmark-20261212/corpus/payloads/*.generate.json; do
  id=$(basename "$f" .generate.json)
  VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh "$f" \
    semantic-multilingual-benchmark "bench-$id" 2>&1 | grep -o '"errors":\[[^]]*\]'
done
# 12/12 -> BACKGROUND_PLATE_UNAVAILABLE drive-background-06
```

Con un asset esplicito il risultato non cambia:

```bash
jq '.items[0].output.render={"background":{"mode":"asset","asset_id":"drive-background-01"}}' \
  docs/tickets/semantic-benchmark-20261212/corpus/payloads/01-totti-it.generate.json > /tmp/p01-bg01.json
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh /tmp/p01-bg01.json \
  semantic-multilingual-benchmark bench-p01-bg01
# BACKGROUND_PLATE_UNAVAILABLE: drive-background-01: ... 16j67if3LUqMeVVSpOjPd5rD0cPwn9l0A ... 404
```

Con `mode:none` il payload passa:

```bash
jq '.items[0].output.render={"background":{"mode":"none"}}' \
  docs/tickets/semantic-benchmark-20261212/corpus/payloads/01-totti-it.generate.json > /tmp/p01-bgnone.json
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh /tmp/p01-bgnone.json \
  semantic-multilingual-benchmark bench-p01-bgnone
# {"ok":true,...}  exit 0
```

## 3. Evidenza che i byte certificati esistono già

```bash
cd ../RenderingGen/assets/backgrounds
sha256sum drive-background-01.mp4 drive-background-05.mp4 background-boxe.mp4 background-boxe-v2.mp4
# 0dffb796fbb3137ba4949facfa01b6cb7bca1a7a375600df2da4eb1258df74c5  drive-background-01.mp4
# 0dffb796fbb3137ba4949facfa01b6cb7bca1a7a375600df2da4eb1258df74c5  drive-background-05.mp4
# c5ccaa3a024059a081923ffc25786642b8ed597e6d25ba3ac7cca92e896fbcba  background-boxe.mp4
# 9fa4486b019542ca1638186194e66b9cdb89efb6417ee567dd421abd42ec867d  background-boxe-v2.mp4
```

Questi hash sono **identici** a quelli del registro (`editorial_backgrounds.go`). Il gate
però non li vede.

## 4. Causa (tre difetti distinti)

1. **Il gate cerca nel posto sbagliato.** `BackgroundAvailabilityGate.localCopy`
   (`internal/app/wiring/scriptpreflight/background_gate.go:77`) cerca solo in
   `casDir/sha[:2]/sha.mp4` e in `mediaDirs/<filename>`. `wire_script.go:502` passa
   `cfg.Storage.FullPath(cfg.Storage.MediaDir + "/backgrounds")` =
   `data/media/backgrounds`, che **non esiste**. La copia che il renderer usa davvero sta
   in `RenderingGen/assets/backgrounds`.
2. **Le identità Drive dei plate generici sono morte.** `drive-background-06`
   (`1bwq06sb…`) e `drive-background-01` (`16j67if3…`) rispondono 404. Il catalogo non lo
   sa: `ValidateEditorialBackgroundCatalog` valida formato e unicità, non raggiungibilità.
3. **Plate non disponibile = errore fatale anche quando non è richiesto.** In
   `collectPreflightBackground` (`internal/capabilities/script/handler_preflight.go:672`)
   la selezione della policy avviene sempre e il suo fallimento è `report.Errors`. Un
   `mode` assente non è "nessun plate", è "plate scelto dalla policy": una scelta
   implicita diventa un requisito implicito.

## 5. Soluzione, per filo e per segno

### Passo A — sblocco operativo immediato (nessuna modifica al codice)

Materializzare in `data/media/backgrounds` i plate certificati che esistono già nel
fixture tree del renderer:

```bash
cd refactored
mkdir -p data/media/backgrounds
for f in ../RenderingGen/assets/backgrounds/*.mp4; do
  ln -sf "$(cd "$(dirname "$f")" && pwd)/$(basename "$f")" data/media/backgrounds/
done
sha256sum data/media/backgrounds/drive-background-05.mp4   # deve combaciare col registro
```

Attenzione: `localCopy` accetta il file solo se lo `SHA256File` calcolato coincide con
`asset.SHA256`; un file con byte diversi ricade su Drive e non sblocca nulla. Per i plate
senza fixture locale questo passo non basta: serve il Passo B o la rivalidazione del Drive
ID con un umano.

Nel frattempo, per i job di certificazione, impostare il plate in modo esplicito:

```bash
jq '.items[0].output.render={"background":{"mode":"none"}}' \
  docs/tickets/semantic-benchmark-20261212/corpus/payloads/01-totti-it.generate.json > /tmp/p01.json
```

Non modificare i payload del corpus in place: sono l'input di riferimento.

### Passo B — il gate deve usare la sorgente che il renderer usa

1. In `internal/config` aggiungere `storage.backgrounds_dir` (stringa, default
   `data/media/backgrounds`), documentata in `config.example.yaml`.
2. In `wire_script.go:502` passare **entrambe** le radici:
   `cfg.Storage.FullPath(cfg.Storage.MediaDir+"/backgrounds")` e
   `cfg.Storage.BackgroundsDir`, se non coincidono.
3. In alternativa (preferibile a medio termine) risolvere l'asset leggendo
   `RenderingGen/assets/backgrounds/manifest.json`, che è la proiezione ufficiale del
   catalogo: `id → sha256` + filename. Il gate usa il **manifest** per trovare il path e
   il registro per il tipo. Una fonte per la ricerca su disco, una per l'identità.
4. Regola invariata e non negoziabile: la copia locale vale solo se
   `sha256(file) == asset.SHA256`. Non allentare questo controllo per far passare il
   preflight.

### Passo C — separare "plate implicito" da "plate richiesto"

In `collectPreflightBackground` (`handler_preflight.go:672`):

1. Se `item.Output.Render.Background == nil` **o** `mode` è vuoto e `asset_id` è vuoto:
   la selezione è implicita. Una selezione implicita non disponibile produce
   `report.Warnings` (`BACKGROUND_PLATE_FALLBACK: <id> non disponibile`) e
   `background_resolved` resta vuoto, **non** `report.Errors`.
2. Se `asset_id` è esplicito e non disponibile: resta `report.Errors`. È la volontà
   dell'autore, non una preferenza.
3. Se `mode == "none"` o `blur_source`: nessun controllo, come oggi.
4. Il builder deve usare la stessa decisione: se il preflight ha registrato un fallback, il
   job non deve poi risolvere il plate morto a `COMPILING_AUDIO`. Aggiungere in `report`
   il campo `background_selected` e farlo consumare al builder (o ripetere la stessa
   selezione availability-aware del ticket 02).

### Passo D — nessun asset "disponibile per dichiarazione"

1. Aggiungere a `EditorialBackgroundAsset` un campo `Availability` **calcolato**
   (`cas|drive|fixture|missing`), non memorizzato a mano, oppure un comando di verifica.
2. Nuovo comando `go run ./cmd/admin backgrounds verify` che per ogni asset prova CAS,
   fixture locali e `Drive.GetFileMeta`, e stampa:
   `id  sha256_ok  local_path  drive_status`.
3. Farlo girare in `make verify-main` come controllo con exit 1 se un asset del pool non
   ha né byte locali né Drive raggiungibile.
4. Rivalidare con un umano i Drive ID morti: o si ricarica il file, o si rimuove l'asset
   dal pool (ticket 02). Non inventare ID.

### Passo E — test di regressione

In `internal/app/wiring/scriptpreflight/background_gate_test.go`:

- `TestBackgroundAvailableFindsCertifiedFixtureRoot`: gate con `mediaDirs` = fixture root
  reale → `available == true` e nessuna chiamata Drive (stub che fallisce se interrogato).
- `TestBackgroundAvailableRejectsByteMismatch`: file presente con hash diverso → cade su
  Drive, non dichiara disponibile.
- `TestBackgroundUnavailableExplicitAssetFailsPreflight`: `mode=asset` + asset morto →
  `report.Errors` con `BACKGROUND_PLATE_UNAVAILABLE`.
- `TestBackgroundUnavailableImplicitAssetWarns`: nessun `background` nel payload + asset
  morto → `report.Warnings`, `Errors` vuoto, `ok:true`.

In `internal/capabilities/script/handler_preflight_background_test.go`: estendere il test
esistente con il caso implicito.

## 6. Criteri di accettazione

```bash
# 1. i 12 payload originali del corpus passano senza modificarli
for f in docs/tickets/semantic-benchmark-20261212/corpus/payloads/*.generate.json; do
  VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh "$f" \
    semantic-multilingual-benchmark "bench-$(basename "$f" .generate.json)" \
    || echo "FAIL $f"
done
# atteso: nessun FAIL

# 2. un plate esplicitamente morto resta un errore (nessuna regressione silenziosa)
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh /tmp/p01-bg01.json ... # exit 1

# 3. mode none invariato
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh /tmp/p01-bgnone.json ... # exit 0
```

## 7. Non obiettivi

- Non aggiungere eccezioni per "semantic-multilingual-benchmark" o per singoli payload.
- Non rendere il gate permissivo: un asset esplicito non disponibile deve restare un
  errore.
- Non toccare il CAS di produzione per far combaciare gli hash.

## Stato di avanzamento

- `StorageConfig.BackgroundsDir` + `BackgroundsPaths()`: il gate legge `data/media/backgrounds` e una radice esterna opzionale.
- `background_gate.go`: cache TTL, `AvailableFunc`, `Invalidate`; il preflight distingue plate implicito (warning + fallback) da plate esplicito (errore).
- `data/media/backgrounds` popolata con 12 symlink ai byte certificati di `../RenderingGen/assets/backgrounds`.
- **Verifica live (2026-12-12, binario ricostruito e servizio riavviato):** preflight dei 12 payload → `ok=true` per 12/12, `errors=0`, 12 warning `BACKGROUND_PLATE_FALLBACK: drive-background-06 non disponibile, uso drive-background-boxe`. Evidenze in `results/preflight/` e `results/preflight/SUMMARY.json`.
- Il fallback è il comportamento voluto: il plate richiesto dalla policy non ha byte certificati e Drive risponde 404, quindi il pool sceglie un plate disponibile invece di bloccare il job.
