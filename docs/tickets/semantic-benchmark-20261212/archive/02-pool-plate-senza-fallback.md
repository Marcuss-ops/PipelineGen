
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 02 — Selezione del plate senza disponibilità: un asset morto nel pool blocca tutti

**Stato:** CHIUSO (verificato in live)
**Priorità:** P0 (amplifica il ticket 01: il pool contiene asset non materializzabili)
**Componente:** `internal/capabilities/mediaregistry/editing_assets_policy.go`, `editorial_backgrounds.go`, `RenderingGen/assets/backgrounds/manifest.json`
**Riferimento:** `refactored` @ `059cb69aa`

## 1. Sintomo

Il pool editoriale contiene 16 plate. Il fixture tree del renderer ne contiene 4. Il
manifest ne dichiara 16, tutti con hash. La selezione `SelectBackgroundForChannel(seed,
channel)` sceglie per seed e non chiede mai se l'asset esiste.

Conseguenza: ogni job che non nomina un plate ha una probabilità di circa 12/16 di
sceglierne uno non materializzabile, e il preflight (ticket 01) lo trasforma in un errore
fatale. I 12 job del corpus sono tutti caduti su `drive-background-06`.

## 2. Evidenza

```bash
cd ../RenderingGen/assets/backgrounds
jq -r '.assets[]? | "\(.id // .asset_id)"' manifest.json | wc -l   # 16
ls *.mp4 | wc -l                                                   # 4 (+ 1 symlink)
```

```bash
cd refactored
jq -r '.editing_assets.backgrounds.pool[]' ops/jobs/editing_assets_policy.yaml | wc -l  # 16
```

Il pool è una proiezione verificata di `DefaultEditingAssetsPolicy()`
(`ops/jobs/editing_assets_policy.yaml`, test `editorial_projection_test.go`), quindi
modificare lo YAML da solo non cambia il comportamento: va cambiato il catalogo Go e la
proiezione nella stessa modifica.

## 3. Causa

1. `SelectBackgroundForChannel` (`editing_assets_policy.go:161`) ordina/ruota il pool per
   seed e restituisce il primo elemento. Nessun predicato di disponibilità, nessun
   fallback, nessuna cache.
2. `manifest.json` del renderer è una proiezione **ottimistica**: dichiara asset che il
   repository non contiene. Nessun test confronta il manifest con i file presenti.
3. Il degrado non è osservabile: non esiste una metrica `background_unavailable_total`,
   quindi il fallimento appare solo come errore di preflight di un job specifico.

## 4. Soluzione, per filo e per segno

### Passo A — selezione availability-aware

1. In `EditingAssetsPolicy` aggiungere:

   ```go
   // SelectAvailableBackground returns the first available plate in the same
   // deterministic rotation as SelectBackgroundForChannel. When nothing is
   // available it returns ErrNoAvailableBackground.
   func (p EditingAssetsPolicy) SelectAvailableBackground(
       seed, channel string, available func(string) bool,
   ) (EditorialBackgroundAsset, []string, error)
   ```

   Il secondo valore è la lista ordinata dei candidati scartati, per la telemetria.
2. L'ordine di rotazione **non** deve cambiare quando un asset manca: si scorre l'ordine
   deterministico e si prende il primo disponibile. Due run con lo stesso seed scelgono lo
   stesso plate finché la disponibilità non cambia (riproducibilità), ma un asset morto
   non ferma il job.
3. `available` arriva dal gate del ticket 01 (CAS + fixture locali + Drive). Passare una
   funzione evita di importare il wiring dentro il registry.
4. Cache della disponibilità per processo (TTL configurabile, default 10 min) per non fare
   N chiamate Drive per payload. Chiave `asset_id → (bool, reason, expiry)`. Invalidarla
   con `force_refresh`.

### Passo B — il preflight usa la stessa funzione

In `collectPreflightBackground`, se il payload non nomina il plate, chiamare
`SelectAvailableBackground` e riportare in `report`:

```
"background_resolved": "drive-background-05",
"background_fallback_from": "drive-background-06",
"warnings": ["BACKGROUND_PLATE_FALLBACK: drive-background-06 non disponibile (...)"]
```

Se nessun plate è disponibile e il payload non lo richiede: warning
`BACKGROUND_PLATE_NONE_AVAILABLE` e job ammesso con `mode:"none"` effettivo. Il renderer
deve ricevere lo stesso valore, altrimenti fallirà dopo il TTS.

### Passo C — integrità del manifest

1. Test `internal/capabilities/mediaregistry/editorial_backgrounds_integrity_test.go`:
   per ogni asset del pool dichiarato dal manifest, se il path relativo esiste,
   `sha256(file) == asset.SHA256`; se non esiste, l'asset deve essere marcato
   `remote_only`.
2. Il manifest generato deve avere il campo `availability`: `local|remote_only|missing`.
   Non è una seconda fonte di verità: è un fatto misurato sul filesystem, rigenerato da
   `make assets-manifest`.
3. `make verify-main` esegue il test. Un asset `local` con hash sbagliato è un errore.

### Passo D — pulizia del pool

1. Con il comando `backgrounds verify` del ticket 01, ottenere la tabella
   `id / sha / local / drive`.
2. Per i 12 asset senza byte e con Drive 404: o si ricaricano i file su Drive con lo
   stesso contenuto, o si rimuovono dal pool. Decisione umana, registrata in questo
   ticket.
3. Aggiornare `editorial_backgrounds.go` **e** la proiezione
   `ops/jobs/editing_assets_policy.yaml` nella stessa modifica; il test di proiezione
   deve restare verde.

### Passo E — osservabilità

Contatori nel report di job e in `/metrics`:

```
background_selected{asset,source=explicit|policy|fallback}
background_unavailable{asset,reason=drive404|no_bytes|hash_mismatch}
```

Un job che parte con `source=fallback` deve dichiararlo anche in `result` per la contact
sheet (ticket 10).

### Passo F — test

- `TestSelectAvailableBackgroundSkipsUnavailableDeterministically`: pool A(dead), B(ok),
  C(ok); seed che punta ad A → B; due chiamate → stesso risultato.
- `TestSelectAvailableBackgroundReturnsErrorWhenNoneAvailable`.
- `TestPreflightReportsFallbackAsWarningNotError`.
- `TestBackgroundManifestMatchesCertifiedHashes`.

## 5. Criteri di accettazione

1. Con `drive-background-06` e `drive-background-01` non disponibili, un payload senza
   plate viene ammesso e risolve un plate disponibile, con warning e
   `background_fallback_from` compilato.
2. Con tutto il pool non disponibile, il payload viene ammesso con `mode:"none"` effettivo
   e warning, non con errore.
3. `make verify-main` fallisce se un asset dichiarato `local` non ha i byte certificati.

## 6. Dipendenze

- Ticket 01 (gate + sorgente locale) fornisce il predicato `available`.
- Ticket 10 (cert editoriale) consumerà `background_fallback_from` nella contact sheet.

## Stato di avanzamento

- `SelectAvailableBackground` + `selectAvailableCandidatesForChannel` in `editing_assets_policy.go`: se il plate scelto non è disponibile si prova il pool e si registra `background_fallback_from`.
- `ErrNoAvailableBackground` distingue "pool vuoto" da "plate esplicito mancante".
- Lo stesso `AvailableFunc` alimenta policy e preflight, quindi le due decisioni non divergono.
- **Verifica live:** la stessa risposta di preflight mostra il fallback in `warnings` e nessun errore; 12/12 casi.
