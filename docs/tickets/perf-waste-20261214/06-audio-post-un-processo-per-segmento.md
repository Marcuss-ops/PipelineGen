# 06 — Un processo ffmpeg per ogni segmento TTS

**Data:** 2026-12-14
**Priorità:** P2 (spreco reale, in parte già sovrapposto al TTS)
**Area:** `internal/app/modules/voiceover/adapters_voiceover_tts.go`
**Stato:** PARZIALE (2026-12-14: Passo 1 fatto, decisione rinviata alla misura)
**Evidenza (misura prima, 2026-12-14, dati di osservabilità 13–14 dicembre):**

```
sqlite3 data/observability/api_requests.db.sqlite "
select s.name, count(*) n, round(avg(s.duration_ms)/1000.0,1) avg_s, round(sum(s.duration_ms)/1000.0,0) total_s
from run_stage_observations s where s.name='audio_post' and s.started_at>='2026-12-13'
group by s.name;"
audio_post   45   4.0 avg   180 s totali (per un job da 45 segmenti)
```

45 processi da ~4 s. Nel run caldo del 14 dicembre `audio_post` sommava ~5,3 s +
5,1 + 4,9 + … per 45 segmenti, dentro una fase `voiceover` da 136 s.

## Sintomo

Ogni segmento TTS passa in un proprio processo ffmpeg per la rimozione dei
silenzi (`RemoveSilence`), poi viene ri-codificato in AAC-LC e ri-probato.

Costo per job: 45 avvii di processo, 45 letture/scritture audio, 45 encode AAC.
La parte di encode è inevitabile solo perché il file viene riscritto; il resto
(spawn, probe, I/O) si può ridurre.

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

### Passo 1 — Misurare prima di cambiare

Aggiungere un contatore per capire quanto pesa lo spawn rispetto all'encode:

```
voiceover_audio_post_total{result}
voiceover_audio_post_spawn_seconds
voiceover_audio_post_encode_seconds
```

Se lo spawn è < 10% del tempo, la strada giusta è il Passo 3 (niente
ri-encode), non il batch.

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

Questa strada tocca il contratto audio: va aperta come sotto-ticket con misure
proprie se il Passo 2 non basta.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `process_voiceover_item_test.go` (esistente, estendere) | 3 segmenti, batch attivo | 1 sola invocazione del media executor, 3 output con lo stesso nome di oggi |
| idem | batch con un segmento non decodificabile | fallback per singolo segmento, errore che nomina il segmento, gli altri 2 completati |
| idem | edit non distruttivi abilitati | nessun encode AAC, durata = durata post-edit |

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

- [ ] Numero di processi ffmpeg per job ridotto (misurato con il contatore).
- [ ] Nomi e durate degli output identici a oggi.
- [ ] Un segmento rotto non fa fallire gli altri (fallback provato).
- [ ] Tempo `audio_post` per job ridotto, misurato prima/dopo.

## Rischi

- Il batch cambia il comportamento in caso di errore: senza fallback per
  segmento si perde la diagnostica. Il fallback è obbligatorio.
- Il Passo 3 cambia il contratto audio: non farlo dentro questo ticket.

## Esito (2026-12-14) — Passo 1 fatto, decisione non ancora possibile

**File modificati**

- `internal/platform/observability/metrics_audio_post.go` (nuovo):
  `voiceover_audio_post_seconds{stage="silence_edit"|"probe"}` e
  `voiceover_audio_post_total{result}`.
- `internal/app/modules/voiceover/adapters_voiceover_tts.go`: i due passi per
  segmento sono cronometrati separatamente. `silence_edit` = un processo che
  spawna, decodifica, filtra e ri-encoda; `probe` = un secondo processo che
  decodifica e basta.

**Perché non ho fatto il Passo 2 o 3**

Il ticket stesso subordina la scelta alla misura: se lo spawn è < 10% del tempo
la strada è il Passo 3 (niente ri-encode), altrimenti il batch. Senza il numero
qualunque scelta sarebbe un'ipotesi, e il Passo 3 cambia il contratto audio
(timeline con edit non distruttivi, durata post-edit, taglio passato al mix
Rust): il ticket vieta esplicitamente di farlo qui.

**Verifica**

```bash
go test ./internal/app/modules/voiceover/ -count=1   # ok
# dopo un job reale:
# rate(voiceover_audio_post_seconds_sum{stage="probe"}[1h])
#   / rate(voiceover_audio_post_seconds_sum{stage="silence_edit"}[1h])
```

**Criteri**

- [x] La misura spawn/encode è raccolta.
- [ ] Numero di processi ffmpeg per job ridotto (richiede la decisione sopra).
- [ ] Tempo `audio_post` per job ridotto, misurato prima/dopo.
