# 06 — Il probe audio avvia un secondo processo per segmento TTS

**Data:** 2026-12-14
**Priorità:** P2 (spreco reale, in parte già sovrapposto al TTS)
**Area:** `internal/app/modules/voiceover/adapters_voiceover_tts.go`
**Stato:** IMPLEMENTATO (2026-12-14: probe eliminato con edit map; misura runtime dopo il deploy ancora aperta)
**Evidenza (misura prima, 2026-12-14, dati di osservabilità 13–14 dicembre):**

```
sqlite3 data/observability/api_requests.db.sqlite "
select s.name, count(*) n, round(avg(s.duration_ms)/1000.0,1) avg_s, round(sum(s.duration_ms)/1000.0,0) total_s
from run_stage_observations s where s.name='audio_post' and s.started_at>='2026-12-13'
group by s.name;"
audio_post   45   4.0 avg   180 s totali (per un job da 45 segmenti)
```

45 eventi `audio_post` da ~4 s ciascuno. Il dato di stage non contava i processi
media; la misura successiva con `voiceover_audio_post_seconds` ha separato i
due passaggi per 25 segmenti. Nel run caldo del 14 dicembre, `audio_post`
registrava circa 180 s cumulati dentro una fase `voiceover` da 136 s (lavoro
per-segmento concorrente, quindi i tempi non sono additivi sul wall).

## Sintomo

Nel percorso normale ogni segmento avviava due operazioni media: rimozione dei
silenzi con ricodifica AAC-LC e un secondo processo per `Probe` del file appena
prodotto. Con 25 segmenti misurati, il primo passo ha richiesto 103,26 s e il
probe 39,82 s: il probe valeva il 27,8% del tempo totale `audio_post`.

## Causa

`internal/app/modules/voiceover/adapters_voiceover_tts.go:297`
(`useCaseAudioAdapter.Process`) chiama per ogni segmento:

```go
if reporter, ok := a.media.(silenceEditReporter); ok {
	edits, err = reporter.RemoveSilenceWithEdits(ctx, in.LocalPath, cleaned)
} else {
	err = a.media.RemoveSilence(ctx, in.LocalPath, cleaned)
}
```

seguito da `Probe(ctx, cleaned)` (`:330`). Una chiamata per segmento, sempre.

## Come risolverlo

### Passo 1 — Misurare prima di cambiare (fatto)

Aggiungere misura per separare la riscrittura dalla lettura di durata:

```
voiceover_audio_post_seconds{stage="silence_edit"|"probe"}
voiceover_audio_post_total{result}
```

La misura live mostra che il processo di probe è una frazione significativa
del tempo. Il fix rimuove quel processo senza modificare il file AAC pulito.

### Passo 2 — Batch per lingua (se lo spawn pesa)

Dove i segmenti di una lingua sono noti prima della sintesi (il fan-out per
scena lo sa già), eseguire un solo ffmpeg con N input e N output:

```bash
ffmpeg -i seg_01.mp3 -i seg_02.mp3 ... -filter_complex \
 "[0:a]silenceremove=start_periods=1:start_threshold=-50dB[a0]; \
  [1:a]silenceremove=start_periods=1:start_threshold=-50dB[a1]" \
 -map "[a0]" -c:a aac -b:a 192k out_01.m4a \
 -map "[a1]" -c:a aac -b:a 192k out_02.m4a
```

Vincoli da rispettare:

- limite sul numero di input per invocazione (proporre 10–20) per non creare
  una riga di comando enorme;
- un errore su un segmento deve dire QUALE segmento è fallito: ffmpeg non lo
  fa, quindi il batch va spezzato e riprovato per singolo segmento in caso di
  errore (fallback, non percorso primario);
- l'ordine e il nome degli output devono restare identici a oggi
  (`cleaned_<stem>.m4a`), o i consumatori a valle non li trovano.

### Passo 3 — Non ri-codificare (guadagno maggiore)

`RemoveSilenceWithEdits` restituisce già la lista di edit (inizio/fine da
tenere). Se la timeline audio sa applicare un taglio senza ri-encodare, il
segmento può restare l'originale con gli edit registrati: si elimina l'encode
AAC per segmento. Serve:

1. che il compilatore della timeline accetti segmenti con edit non distruttivi
   (verificare `internal/capabilities/scripts/audio/` e `AudioPlan`);
2. che la durata usata per lo scene timing sia quella post-edit (oggi viene dal
   probe del file pulito, `:330`);
3. che il mix Rust riceva il taglio come parametro, non come file nuovo.

Questa strada tocca il contratto audio e non serve per eliminare il probe
misurato; resta fuori da questo ticket.

### Fix applicato (2026-12-14)

`TTSOutput.Duration` arriva al post-process insieme al path. Se il media executor
fornisce `RemoveSilenceWithEdits`, `audio.CleanedDurationUS` valida gli
intervalli e calcola `durata sorgente − silenzi rimossi`. In quel percorso non
si esegue più `Probe`: resta una sola operazione media per segmento. Se il
reporter non c'è o manca la durata sorgente, il probe rimane come fallback.
Nomi `cleaned_<stem>.m4a`, encode e hash del file pulito non cambiano; una edit
map incoerente fallisce con un errore esplicito invece di inventare una durata.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `adapters_voiceover_tts_test.go` | reporter con edit map e durata sorgente | zero probe, nome output invariato, durata derivata e hash del file pulito |
| idem | durata sorgente non disponibile | probe di compatibilità eseguito una volta |
| `edit_map_test.go` | tagli validi e intervalli fuori sorgente | durata corretta o errore tipizzato |

## Verifica

```bash
go test ./internal/app/modules/voiceover/... ./internal/capabilities/voiceover/...
```

Dopo un job reale:

```bash
sqlite3 data/observability/api_requests.db.sqlite "
select count(*) n, round(sum(duration_ms)/1000.0,1) total_s
from run_stage_observations where name='audio_post' and started_at>=date('now','-1 day');"
```

Esito atteso: tempo totale `audio_post` più basso a parità di numero di segmenti.

## Criterio di chiusura

- [x] Numero di processi ridotto da due a uno nel percorso standard con edit map; il conteggio `probe` dopo il deploy lo verifica runtime.
- [x] Nomi invariati e durata pulita derivata dalla stessa timeline delle edit.
- [x] Il processamento resta per-segmento: un errore è isolato al proprio segmento; non esiste un batch che possa propagare il guasto agli altri.
- [ ] Tempo `audio_post` per job ridotto, misurato prima/dopo.

## Rischi

- La durata derivata è quella della timeline logica: il confronto post-deploy
  deve verificare che il mux AAC non aggiunga una differenza significativa di
  durata rispetto al probe della versione precedente.
- Un edit map incoerente fallisce esplicitamente; solo i dati mancanti usano il
  fallback `Probe`, così non si nascondono metadati corrotti.
- La rimozione della ricodifica AAC cambia il contratto e resta fuori ticket.

## Esito (2026-12-14) — probe rimosso dal percorso normale

**File modificati**

- `internal/capabilities/audio/edit_map.go`: `CleanedDurationUS` valida e
  deriva la durata dal sorgente e dalle regioni rimosse.
- `internal/capabilities/voiceover/service/ports_synthesis.go` e
  `process_segment_synthesis.go`: passano la durata TTS al post-process.
- `internal/app/modules/voiceover/adapters_voiceover_tts.go`: salta `Probe`
  quando l'executor fornisce l'edit map; mantiene il probe come fallback.
- La metrica `voiceover_audio_post_seconds{stage="probe"}` verifica che i
  probe siano scesi a zero dopo il deploy.

La misura prima live catturata sul servizio (25 segmenti) è stata `103.256 s`
per `silence_edit` e `39.823 s` per `probe`; il probe era il 27,8% del tempo
complessivo `audio_post`. È stata quindi scelta la rimozione del secondo
processo senza cambiare il file AAC né il contratto audio.

**Verifica**

```bash
go test ./internal/app/modules/voiceover/ -count=1   # ok
go test ./internal/capabilities/audio ./internal/capabilities/voiceover/... -count=1 # ok
```

La misura dopo va raccolta su un job reale successivo al deploy. Il job live
non è stato inviato in questa sessione.

**Criteri**

- [x] Misura prima raccolta e usata per scegliere il fix.
- [x] Il percorso standard elimina un processo media di probe per segmento.
- [x] Testano il nome, la durata derivata, la edit map non valida e il fallback.
- [ ] Misura dopo su un job reale successivo al deploy.
