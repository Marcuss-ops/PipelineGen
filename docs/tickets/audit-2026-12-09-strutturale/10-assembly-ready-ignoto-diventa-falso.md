# 10 — `assembly_ready` ignoto diventa `false` senza motivo nel dettaglio asset

**Data:** 2026-12-09
**Priorità:** P3 (osservabilità: non blocca un render, non lascia capire perché)
**Osservato durante:** selezione clip per `totti-ilary-20261209-glitch-r7`
**Area:** `internal/capabilities/assets/operator/inventory_types.go`,
`internal/platform/postgres/media/operator_inventory_*`
**Stato:** RISOLTO NEL CODICE — commit `7e8f0c08a`; verifica live al prossimo deploy

---

## 1. Cosa è successo

Due clip dello stesso catalogo, entrambi `ACTIVE`/`READY`/`INDEXED`, rispondono
così al dettaglio operatore:

| asset | `assembly_ready` | `assembly_ready_reason` | `duration_ms` | `fps` | `width×height` |
|---|---|---|---|---|---|
| `yt_2pj0Qx8wgHA_0_58_v1` | `false` | `null` | 58000 | `null` | `null×null` |
| `yt_iRLn4csjNPM_776_881_v1` | `false` | `null` | 105000 | `null` | `null×null` |
| `yt_TP1mShMhgzE_0_44_v1` | `true` | `null` | 44000 | `24/1` | `1920×1080` |

Per il terzo il verdetto è positivo e i fatti video ci sono. Per i primi due
non c'è **nessun** fatto video e nessun motivo: il campo
`assembly_ready_reason` è assente. Il commento del tipo lo dice esplicitamente:

```go
// AssemblyReady reports whether the indexed bitstream satisfies the
// VELOX_ASSEMBLY_READY_V1 contract ... It is false for a row that was never
// measured: unknown is not ready.
AssemblyReady bool `json:"assembly_ready"`
```

La scelta "fail-closed" è corretta per il montaggio, ma qui **distrugge il
tri-stato** che il resto del sistema usa: la search espone
`AssemblyReady *bool` con `null` = mai misurato, e il preflight rifiuta un
clip con «profilo video non misurato». Nel dettaglio operatore, invece,
"mai misurato" e "misurato e non montabile" sono lo stesso `false` senza
motivo.

## 2. Impatto

- Un clip rifiutato dal preflight perché **non misurato** è indistinguibile da
  un clip con un difetto reale (`off_gop_grid`, B-frame, GOP aperto). Non si
  sa se rifare il probe o scegliere un altro clip.
- L'inventario di selezione non può rispondere alla domanda che il runbook gli
  attribuisce («which clips can I copy?»): `false` senza motivo obbliga ad
  aprire il preflight o il probe per capire.
- Nel run r7 un clip è stato scelto come pronto e poi scartato: il costo è un
  giro di verifica manuale, non un render sbagliato (il preflight è
  fail-closed).

Nota: la riga non misurata non ha né `video_width`/`video_height` né `fps` nel
metadata. Quei campi sono già la prova che il probe non è mai avvenuto; il
problema è che il verdetto non lo dice.

## 3. Cosa proporre

1. Nel read model operatore usare un tri-stato come nella search
   (`*bool` con `null` = mai misurato) **oppure** aggiungere un campo esplicito
   `assembly_ready_known: false` senza cambiare il significato di
   `assembly_ready`. La seconda opzione non rompe i consumer esistenti.
2. Quando il verdetto è `false` **misurato**, popolare
   `assembly_ready_reason` con lo stesso vocabolario del preflight.
3. Lasciare i filtri SQL `assembly_ready=true|false` come sono: il filtro è
   già documentato come "unmeasured non matcha nessuno dei due".

## 4. Criteri di accettazione

- [x] Il dettaglio asset distingue "mai misurato" da "misurato non pronto"
      (campo esplicito o puntatore nullo).
- [x] Un asset misurato non pronto espone un `assembly_ready_reason` non vuoto.
- [x] Un asset mai misurato espone `assembly_ready_known:false` (o `null`) e
      nessun motivo inventato.
- [x] Test: riga legacy senza metadata, riga con metadata non conforme, riga
      certificata.

## 5. Verifica

```bash
cd refactored
for a in yt_2pj0Qx8wgHA_0_58_v1 yt_iRLn4csjNPM_776_881_v1 yt_TP1mShMhgzE_0_44_v1; do
  curl -sS "http://127.0.0.1:8000/api/assets/operator/assets/$a" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    | jq '{id,assembly_ready,assembly_ready_reason,assembly_ready_known,fps:.metadata.video_fps}'
done
```

## 6. Rischi

- Cambiare `assembly_ready` da `bool` a puntatore rompe i client che leggono
  il JSON come booleano: preferire il campo aggiuntivo.
- Un `assembly_ready_reason` popolato a mano nel read model duplica la logica
  del preflight: va letto dalla stessa funzione che produce il verdetto.

## 7. Risoluzione (2026-12-09, commit `7e8f0c08a`)

Scelta l'opzione non breaking: `assembly_ready` resta un booleano (fail-closed
per il montaggio) e accanto arrivano due campi.

- `AssetInventoryItem` espone `assembly_ready_known` (false = mai misurato) e
  `assembly_ready_reason` (vuoto se pronto o ignoto).
- `assemblyReadinessFromMetadataJSON` sostituisce il vecchio helper booleano:
  decodifica `metadata_json` una volta, ricostruisce i fatti con
  `assemblyready.FromMetadata` e restituisce `(known, ready, reason)`. Il
  motivo è `strings.Join(facts.Deficiencies(), ", ")`, cioè lo STESSO
  vocabolario che il preflight stampa nel 422: nessuna seconda tabella di
  verdetti.
- Lista e dettaglio passano dallo stesso `scanOperatorItems`, quindi il
  tri-stato è coerente sulle due gambe; il filtro SQL `assembly_ready=true|false`
  resta invariato (l'ignoto non matcha nessuno dei due).

Verifica nel repo:

```text
go test ./internal/platform/postgres/media ./internal/capabilities/assets/operator   OK
```

`TestAssemblyReadinessFromMetadataJSON` copre esattamente la matrice richiesta:
riga certificata (`known=true, ready=true, reason=""`), riga legacy senza
metadata (`known=false`), metadata illeggibile (`known=false`), probe senza
fatti (`known=true, ready=false, reason≠""`), avcC non certificato e
1280-wide (`known=true, ready=false`).

Residuo: la prova `curl` di §5 sul dettaglio reale richiede il redeploy; il
server in esecuzione è precedente a questo codice e il deploy è bloccato dal
tree sporco dell'agente parallelo.
