# [P0] `percheck_metadata_key_registry` protegge un whitelist fantasma (`["X"]`) e il registry non ha funzioni

**Priorità:** P0
**Stato:** CLOSED (2026-12-05)
**Area:** SSOT / governance / documentazione stale
**Owner suggerito:** `internal/kernel/asset/detail` + architecture-governance
**Rischio regressione:** Medio (il gate, una volta corretto, inizierà a vedere le violazioni vere)

## Evidenze

Il registry canonico dichiara di essere l'unica autorità e di esporre funzioni pubbliche:

- `internal/kernel/asset/detail/metadata_registry.go:18` — "the archcheck forward-prevention gate `percheck_metadata_key_registry` enforces the invariant at CI time."
- `internal/kernel/asset/detail/metadata_registry.go:22-27` — "Each entry MUST use the SINGLE-LINE struct-literal shape: `{Key: "X", Owner: "Y", Type: "Z", Doc: "W"}`. […] multi-line struct literals defeat the parser and surface as a `registry_canonical_empty` CI violation."
- `internal/kernel/asset/detail/metadata_registry.go:87` — `var allowedMetadataKeys = []MetadataKeySpec{` con **due** entry scritte su **più righe** (`:88-99`).
- `internal/kernel/asset/detail/metadata_registry.go:102,122,134,145,165` — cinque blocchi di commento descrivono `AllowedMetadataKeys()`, `HasMetadataKey()`, `ValidateMetadataKeyShape()`.
- `rg -n '^func ' internal/kernel/asset/detail/metadata_registry.go` → **nessun risultato**. Il file (167 righe) contiene solo commenti e la `var`.

Il parser del gate legge riga per riga:

- `cmd/archcheck/scan/governance/ssot_facts.go:175-177` — `metadataKeyEntryRe = regexp.MustCompile(\`\{\s*Key:\s*"([^"]+)"\s*,\s*Owner:\s*"([^"]+)"\s*,\s*Type:\s*"([^"]+)"\`)`
- `cmd/archcheck/scan/governance/ssot_facts.go:321-327` (identico a HEAD, dove è `:314-316`) — per ogni riga esegue il regex **prima** di controllare se è un commento (`m := metadataKeyEntryRe.FindStringSubmatch(line)` precede `ssotIsComment`).

Riproduzione esatta del parser sul file canonico:

```text
$ rg -n '\{\s*Key:\s*"([^"]+)"\s*,\s*Owner:\s*"([^"]+)"\s*,\s*Type:\s*"([^"]+)"' \
    internal/kernel/asset/detail/metadata_registry.go
23://     shape: `{Key: "X", Owner: "Y", Type: "Z", Doc: "W"}`.
```

L'unica riga che matcha è **l'esempio dentro il commento** alla riga 23. Il whitelist effettivo del gate è quindi `["X"]` (owner `"Y"`, type `"Z"`), mentre `youtube.channel_id` e `youtube.video_id` — le due entry reali — non vengono viste affatto.

Verificato anche contro HEAD, per escludere che sia un artefatto del worktree: `git show HEAD:internal/kernel/asset/detail/metadata_registry.go` ha **0** funzioni e la stessa entry-commento alla riga 23; `git show HEAD:cmd/archcheck/scan/governance/ssot_facts.go` ha lo stesso ordine regex→commento. Il file del registry non è modificato dal 2026-12-03 (`c376c7b32`); il diff del worktree su `ssot_facts.go` riguarda solo i model ID, non questo parser.

Il gate non ha emesso `registry_canonical_empty` perché il commento ha prodotto una entry; ha emesso solo un warning (`percheck_metadata_key_registry registry-config: 1 comment-only Key: reference(s)`), che ha contribuito a saturare `max_warnings=31`.

## Perché è un problema architetturale

1. **Il gate non protegge il fatto che dichiara di proteggere.** La conoscenza "chiavi metadata ammesse" vive in un registry che il runtime non può interrogare (nessuna funzione) e che il gate legge in modo sbagliato (whitelist `["X"]`). È l'esempio più puro del principio richiesto: *un gate non deve contenere una seconda copia della conoscenza che sta cercando di proteggere* — qui ne contiene una **diversa**.
2. **Falso negativo e falso positivo insieme.** Una nuova chiave namespaced legittima (`provider.*`) verrebbe rifiutata; le due chiavi canoniche non sono riconosciute. Non esiste stato in cui il gate dica la verità.
3. **La documentazione descrive API inesistenti.** Cinque commenti affermano che produttori e consumatori "MUST call this helper": un futuro sviluppatore/agente implementerà contro un contratto che non esiste (documentazione stale come rischio architetturale).
4. **Accoppiamento testo→governance.** La correttezza del gate dipende dal formato di un commento. Qualunque riformattazione (gofmt non tocca i commenti, ma un edit sì) cambia silenziosamente l'esito.

## Fatto duplicato / owner

- Fatto: "l'insieme delle chiavi `Asset.Metadata` ammesse" — oggi rappresentato tre volte: la `var` (non eseguibile), il commento-esempio (che è ciò che il gate legge), e la prosa che descrive funzioni assenti.
- **Owner canonico raccomandato:** `internal/kernel/asset/detail/metadata_registry.go` come **codice eseguibile**, esportato e consumato dal gate tramite import (o da un artefatto generato), non tramite regex sui commenti.

## Intervento consigliato

1. Aggiungere le funzioni realmente promesse: `AllowedMetadataKeys()`, `HasMetadataKey(key string) bool`, `ValidateMetadataKeyShape(key string) error`.
2. Rendere le entry canoniche a linea singola (o, meglio, far leggere al gate la funzione esportata invece del sorgente).
3. Nel parser: saltare le righe di commento **prima** di applicare il regex, così un esempio nella documentazione non può diventare il whitelist.
4. Allineare il conteggio (il commento parla di 3 entry iniziali, il codice ne ha 2) o correggere il commento.
5. Aggiungere un test che asserisca che il whitelist parsato è esattamente l'insieme delle entry reali (non un valore che cambia con un commento).

## Cosa eliminare dopo la migrazione

- Il parsing regex del file canonico in `ssot_facts.go` (sostituito dall'import della funzione).
- I blocchi di commento duplicati che descrivono la stessa funzione più volte.
- L'esempio `{Key: "X", ...}` se resta nel sorgente: è la sorgente del bug.

## Verifica

```text
go test ./cmd/archcheck/scan/governance/ -run MetadataKey -count=1
go run ./cmd/archcheck --strict        → atteso: nessun registry_canonical_empty, nessun falso positivo su youtube.*
```
Test negativo da aggiungere: aggiungere una chiave namespaced non registrata in un file di prova e verificare che il gate fallisca; aggiungere una chiave registrata e verificare che passi.

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** `internal/kernel/asset/detail/metadata_registry.go` è ora eseguibile: `MetadataKeySpec` (chiave, namespace, shape, doc), `AllowedMetadataKeys()`, `HasMetadataKey`, `ValidateMetadataKeyShape`, `ErrMalformedMetadataKey`. `percheck_metadata_key_registry` non estrae più la whitelist dal sorgente: legge `detail.AllowedMetadataKeys()` compilata, quindi il gate non contiene più una seconda copia della conoscenza che protegge. La whitelist fantasma `["X"]` e i test `CanonicalMissing`/`CanonicalEmpty` (con l'helper `writeFakeMetadataKeyRegistry`) sono stati eliminati.

**Verifica eseguita.**

```text
go test ./cmd/archcheck/... -count=1   → ok (nuovi test in metadata_registry_test.go,
                                         percheck_metadata_key_registry_test.go, ssot_registry_test.go)
go run ./cmd/archcheck --strict        → passed=true
```
