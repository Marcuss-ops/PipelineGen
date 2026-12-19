# 08 — Ritirare il contratto legacy V2

**Priorità:** P0 (complessità strutturale, due modi per dire la stessa cosa)
**Stato:** APERTO
**File:** `internal/kernel/script/contract_version.go`
**Costanti:** `EnvelopeVersionLegacy = 2`, `EnvelopeVersionCanonical = 3`

## 1. Stato attuale

Il contratto V2 è ancora accettato. Mantiene sei spelling duplicati:

| Campo legacy | Campo canonico |
|---|---|
| `items[*].script_params.force_refresh` | `force_refresh` dell'envelope |
| `items[*].script_params.voiceover_group` | `items[*].output.voiceover_group` |
| `items[*].output.audio` | `items[*].audio` |
| `items[*].map_type` | `items[*].map_presentation.style` |
| `items[*].map_camera_animation` | `items[*].map_presentation.camera` |
| `items[*].map_label_animation` | Composizione canonica della mappa |

V3 rifiuta questi campi con un messaggio che nomina il percorso. V2 li
reinterpreta. Il costo non è il parsing: è dover correggere ogni comportamento
in due percorsi e non sapere quale valore ha vinto.

## 2. Soluzione completa

### Fase A — Inventario dei produttori

Trovare ogni payload V2 attivo:

```bash
cd refactored
rg -l '"version"\s*:\s*2' --glob '*.json' ops docs tests | sort
rg -n 'force_refresh|voiceover_group|map_type|map_camera_animation|map_label_animation' \
  --glob '*.json' --glob '*.yaml' ops docs tests | sort
```

Classificare:

- template operativi correnti → migrare a V3;
- payload storici in `ops/jobs/**` → non toccare, servono come replay; il
  convertitore offline li legge;
- fixture di test → migrare o marcare esplicitamente come test V2;
- frontend/CLI → aggiornare il costruttore.

### Fase B — Convertitore offline

Prima di ritirare V2, aggiungere un comando una tantum (non nel runtime):

```bash
go run ./cmd/velox payload upgrade-v3 --in old.json --out new.json
```

Regole:

- `version: 2` → `3`;
- sposta i sei campi legacy nel campo canonico;
- se entrambi presenti con valori diversi → errore, non scelta silenziosa;
- se il campo legacy è presente con lo stesso valore del canonico → rimuovi il
  legacy;
- non toccare nient'altro; output deterministico.

### Fase C — Ritiro runtime

1. `IsSupportedEnvelopeVersion` accetta solo 3.
2. `RetiredContractFieldReason` resta per il messaggio utile.
3. Il decoder strict rifiuta `version: 2` con:
   `version 2 is retired; run "velox payload upgrade-v3" and resubmit`.
4. Rimuovere i rami di reinterpretazione V2 dal builder e dal resolver.
5. Rimuovere i test che dipendono da V2, sostituendoli con test del
   convertitore e test di rifiuto.

### Fase D — Documentazione

Aggiornare `GUIDA-JOB-SCRIPT-GENERATE.md`,
`docs/operations/script-generate-payload-schema.md` e i template in `ops/`.

## 3. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Payload V2 | 400 con messaggio che nomina il convertitore |
| Payload V3 con campo legacy | 400 con percorso JSON |
| Convertitore su un payload V2 reale | V3 identico a una migrazione manuale |
| Convertitore con valori in conflitto | errore, nessun output |
| Tutti i template correnti | V3, preflight verde |
| Replay storico | convertito offline e accettato |

## 4. Comandi di verifica

```bash
cd refactored
go test ./internal/kernel/script/ ./internal/capabilities/script/ -count=1
go run ./cmd/velox payload upgrade-v3 --in <payload-v2>.json --out /tmp/v3.json
go run ./cmd/velox preflight --payload /tmp/v3.json   # o l'endpoint equivalente
```

## 5. Rischi e rollback

- **Rischio:** un cliente esterno invia ancora V2. Mitigazione: telemetria
  `script_envelope_version_total{version=2}` per almeno una settimana prima del
  ritiro; se il traffico non è zero, soft-deprecate con data.
- **Rischio:** un template dimenticato. Mitigazione: il comando di inventario
  in Fase A diventa un test che fallisce se trova `"version": 2` fuori da
  `ops/jobs` storici.
- **Rollback:** ripristinare `IsSupportedEnvelopeVersion` e i rami V2; il
  convertitore è additivo.

## 6. Dipendenze

- Nessuna cross-repo.
- Ticketing separato per il frontend se è in un altro repository.
