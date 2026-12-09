# 04 — Decidere il profilo avcC prima di preparare i frammenti

**Priorità:** P0 (può ripetere l'intero handoff)
**Stato:** **FATTO** (2026-12-09, commit `0d21c73cf`) — resta solo la
certificazione live
**File:** `internal/capabilities/scripts/finaljob/final_job_plan_prepare.go`,
`internal/platform/media/finaljob/window_copyable.go`
**Funzioni:** `finalJobEarlyLaneIdentity`, `FragmentWindowCopyable`;
`prepareFinalJobSegmentsWithLaneFallback` resta come rete di sicurezza

## 1. Sintomo

```go
prepared, err := finalJobPrepareSegments(ctx, preparer, work)
if err != nil && identity != "" && identity != CanonicalVideoExtradataSHA256 &&
    errors.Is(err, segmentcontract.ErrFragmentNotCopyable) {
    for index := range work {
        work[index].request.ExtradataSHA256 = ""
    }
    prepared, err = finalJobPrepareSegments(ctx, preparer, work)
}
```

Se **una** finestra viene rifiutata dalla lane copy-only, l'intero handoff
viene rieseguito nella lane canonica libx264. Con 40 segmenti, il secondo
passaggio può riusare cache compatibili, ma ripete la procedura di
preparazione, i probe e le pubblicazioni già fatte.

Il vincolo che tutti i segmenti abbiano la stessa identità decoder è corretto.
Il difetto è **quando** viene decisa: dopo aver già provato a produrre i byte.

## 2. Cosa esiste già

`negotiateFinalJobHandoffIdentity` interroga il preparatore **prima** della
preparazione e restituisce l'avcC comune. Quindi la decisione anticipata esiste
già a livello di identità; manca la verifica anticipata che **ogni finestra**
sia copyable in quella identità.

Il preparatore conosce i metadati certificati della sorgente: `copy_eligible`,
`first_frame_keyframe`, `closed_gop`, `extradata_sha256`, `source_in_us`,
`duration_us`, `frame_count`, `width`, `height`, `fps_num`, `fps_den`,
`time_base`, `audio_streams`. Sono gli stessi fatti che
`finalJobSourceIsExactPreparedFragment` e `certifyFragment` usano.

## 3. Soluzione completa

### Fase A — Predicato di copyability per finestra

Estrarre in `internal/platform/media/finaljob` una funzione pura:

```go
// FragmentWindowCopyable reports whether the certified source metadata proves
// that this exact window can be cut by packet copy under identity.
func FragmentWindowCopyable(source map[string]any, request segment.VideoSegmentRequest, identity string) error
```

Deve verificare, senza avviare FFmpeg:

- `profile_id` ammesso (`finalJobSegmentProfile` o
  `OverlayVideoOnlyProfileID`);
- `extradata_sha256 == identity`;
- `copy_eligible`, `first_frame_keyframe`, `closed_gop` veri;
- `source_in_us == request.SourceInUS` e `duration_us` coerente con
  `FrameCount` a 24 fps;
- `frame_count == request.FrameCount`;
- geometria 1920×1080, `fps_num/den` 24/1, `time_base` ammesso;
- `audio_streams == 0` quando il profilo non è video-only.

La funzione deve restituire un errore **tipizzato** che nomina il fatto
mancante, così il log dice quale finestra ha fatto scegliere la lane canonica.

### Fase B — Usarla prima della preparazione

In `prepareFinalJobVideoSegments`, dopo `negotiateFinalJobHandoffIdentity` e
prima di `prepareFinalJobSegmentsWithLaneFallback`:

```go
if identity != "" && identity != kernelmedia.CanonicalVideoExtradataSHA256 {
    for _, item := range work {
        if err := finaljob.FragmentWindowCopyable(item.source, item.request, identity); err != nil {
            zap.L().Info("final_job lane decision: canonical libx264",
                zap.String("segment", item.request.SegmentID),
                zap.String("reason", err.Error()))
            identity = ""
            for index := range work {
                work[index].request.ExtradataSHA256 = ""
            }
            break
        }
    }
}
```

La lane canonica viene scelta **una volta**, prima di produrre byte. Il
fallback a runtime resta come rete di sicurezza per i casi che solo il probe
dei byte può scoprire (es. un GOP che non chiude nonostante i metadati), ma
non è più il percorso normale.

### Fase C — Rendere il fallback rumoroso

Se il fallback scatta ancora, il log deve contenere:

- `segment_id`, `source_sha256`, `source_in_us`, `frame_count`;
- `identity` rifiutata;
- il fatto che `FragmentWindowCopyable` non aveva previsto.

Aggiungere un contatore `final_job_lane_fallback_total` con label
`reason=metadata_miss|byte_probe`.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Piano con una finestra non copyable nei metadati | nessun primo passaggio copy-only; `prepared` una sola volta |
| Piano con tutte le finestre copyable | lane nativa, nessun fallback |
| Finestra con `closed_gop=false` | lane canonica decisa prima |
| Finestra con `extradata_sha256` diversa | lane canonica decisa prima |
| Conteggio `finalJobPrepareSegments` | 1 per handoff nei casi metadata-detectable |

## 5. Comandi di verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob/ -run 'Test.*Lane|Test.*Identity|Test.*Copy' -count=1 -v
go test ./internal/platform/media/finaljob/ -count=1
```

Aggiungere un test che usa un preparatore fake e conta le chiamate a
`PrepareVideoSegment`: con una sorgente non copyable, deve essere chiamato una
volta per segmento, non due.

## 6. Rischi e rollback

- **Rischio:** il predicato anticipato è più severo del probe reale e sceglie
  la lane canonica anche quando il copy sarebbe possibile. Mitigazione: il
  predicato deve accettare esattamente i profili che `certifyFragment` accetta;
  un test di equivalenza su un corpus di metadati certificati.
- **Rischio:** il predicato è più permissivo e il fallback scatta ancora.
  Mitigazione: contatore e log; il comportamento resta corretto, solo più
  lento.
- **Rollback:** rimuovere la chiamata anticipata; il fallback esistente resta.

## 7. Dipendenze

- Nessuna cross-repo.
- Utile dopo il ticket 07 (autorità unica del profilo), perché il predicato
  deve usare la stessa definizione di profilo del renderer.

## 8. Esito dell'implementazione (2026-12-09)

Commit `0d21c73cf`.

| Elemento | Dove |
|---|---|
| Predicato puro | `internal/platform/media/finaljob/window_copyable.go:FragmentWindowCopyable` |
| Decisione anticipata | `finalJobEarlyLaneIdentity`, chiamata nella Phase 1c di `prepareFinalJobVideoSegments` |
| Test del predicato | `window_copyable_test.go` — 13 casi, uno per fatto che blocca la lane |
| Test della decisione | `final_job_plan_prepare_lane_test.go` — 3 casi |

### 8.1 Come decide

Dopo la negoziazione e **prima** di `prepareFinalJobSegmentsWithLaneFallback`:

```go
identity = finalJobEarlyLaneIdentity(work, identity)
for index := range work {
    work[index].request.ExtradataSHA256 = identity
}
```

`finalJobEarlyLaneIdentity` restituisce l'identità invariata se è vuota o
canonica (non c'è nulla da decidere), altrimenti interroga ogni finestra. Al
primo fatto che il certificato smentisce, logga `segment` + `handoff_avcc` +
`reason` e restituisce `""`, cioè la lane canonica per **tutto** l'handoff.

### 8.2 Perché il predicato è conservativo

- Misura la finestra **allineata al GOP** (`(SourceInUS / 2s) * 48`), la stessa
  che il preparatore copia davvero, non l'offset richiesto.
- Richiede `copy_eligible`, `first_frame_keyframe`, `closed_gop`, avcC uguale,
  geometria 1920×1080, 24/1, frame count che copre la finestra.
- Per il profilo V1 richiede `audio_streams == 0` esplicito; il profilo
  video-only certifica da sé l'assenza di audio.
- Un `time_base` dichiarato e non ammesso blocca; un `time_base` assente no,
  perché la lane copy ri-temporizza comunque l'output.

Il probe dei byte (`sourceCensus`) resta l'autorità: il predicato evita un
tentativo che i metadati già smentiscono, non sostituisce la verifica.

### 8.3 Verifica eseguita

```bash
go test ./internal/platform/media/finaljob/ \
  -run 'TestFragmentWindowCopyable' -count=1
# ok  .../internal/platform/media/finaljob  0.018s

go test ./internal/capabilities/scripts/finaljob/ \
  -run 'TestFinalJobEarlyLaneIdentity' -count=1
# ok  .../internal/capabilities/scripts/finaljob  0.168s

go test ./internal/platform/media/finaljob/ ./internal/capabilities/scripts/finaljob/ -count=1
# ok (entrambi i package, 2.523s + 0.475s)
```

Il pre-commit gate ha eseguito build e vet dei due package: verde.

### 8.4 Cosa resta

- Una run reale con un piano misto (una finestra copyable, una no) per
  verificare che il receipt riporti `canonical` senza un primo passaggio
  copy-only. Il test unitario prova la decisione, non il contatore di run.
- Nessuna modifica al contratto Master/worker: la lane canonica esisteva già.
