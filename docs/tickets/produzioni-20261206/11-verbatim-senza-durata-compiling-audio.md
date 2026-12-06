# Segmenti narrazione `source_text_verbatim` senza durata: `has no usable duration` in `COMPILING_AUDIO`

**Status:** RESOLVED (2026-12-06) — durata stimata da parole/rate
**Priority:** P2 (blocca i job con testi forniti dall'operatore)
**Area:** Script generation / compilazione audio / durata del parlato
**Observed:** 2026-12-05, run `produzioni-20261205` (serie `r12`/`r13`)
**Payload:** `ops/jobs/produzioni-20261205/` (serie `r12`/`r13`, testi verbatim)

## Problema

Dopo aver risolto la race sugli `.ass`, due job si sono fermati prima del
render:

```text
compile canonical audio plan failed: scene contesto-01
clip yt_R4cvKf7y3e8_965_1011_v1 has no usable duration
(COMPILING_AUDIO_FAILED)
```

I segmenti contesto usavano `source_text_verbatim` (testo curato
dall'operatore, non rigenerato dal modello) e non dichiaravano una durata. Il
clip associato non copre il parlato: la scena resta senza durata calcolabile.

## Causa

La durata della scena era quella prodotta dalla generazione TTS del testo.
Passando a `source_text_verbatim` il testo non viene rigenerato, quindi manca
sia il `duration_ms` esplicito sia il valore derivabile dalla sintesi. Il
compilatore non stima la durata dal numero di parole e non ha un default
accettabile.

## Impatto

- Due job (Contorno e Riina Jr) persi dopo aver superato generazione e `.ass`.
- Il recupero ha richiesto di leggere i sei `script.json` già riusciti, estrarre
  le durate dei segmenti corrispondenti e reinserirle a mano nei payload.
- Due contesti avevano una durata ereditata superiore a quella del clip
  sorgente: è stato necessario allineare la finestra del contesto alla clip.

## Correzione applicata (workaround)

- `duration_ms` per ogni segmento verbatim, copiato dagli script riusciti.
- Finestra dei contesti riallineata alla durata del clip quando la durata
  ereditata la superava.

## Correzione richiesta

1. Derivare la durata di un segmento verbatim da `parole / words-per-second`
   della voce e del `tts_rate` in uso, con lo stesso calcolo usato per la
   stima di cui al ticket 07.
2. Validare in preflight che ogni segmento verbatim abbia una durata > 0 e che
   la finestra non superi la sorgente.
3. Se la durata è ambigua, fallire nominando segmento, clip e parole.

## Criteri di accettazione

- [x] Un payload verbatim senza `duration_ms` viene accettato con durata
      stimata: `ApplyExplicitSegmentDuration` usa `EstimateSpeechDurationMS`
      (`TestApplyExplicitSegmentDurationEstimatesVerbatimText`).
- [x] Nessun job arriva a `COMPILING_AUDIO` con `has no usable duration` per
      un verbatim non vuoto: la stima è sempre > 0 e precede la compilazione.
- [x] Test con un segmento verbatim e un clip più corto del parlato:
      `TestSceneDurationResolverKeepsNarrationLongerThanShortClip` (4 s di clip,
      9,2 s di parlato: vince la narrazione, la clip congela l'ultimo frame).

## Correzione applicata il 2026-12-06

- Nuovo `kernel/script/speech_duration.go::EstimateSpeechDurationMS` (150 wpm
  canonici, mai zero per testo non vuoto).
- `ApplyExplicitSegmentDuration` stima la durata dei segmenti
  `source_text_verbatim` quando il payload non la dichiara, invece di lasciarli
  arrivare a `COMPILING_AUDIO` con `has no usable duration`.
- Test: `speech_duration_test.go` e `segment_verbatim_duration_test.go` (PASS).
- Verifica runtime (2026-12-06): `contesto-02` è arrivato a 7.200 ms stimati con
  durata fisica clip 58 s, senza `has no usable duration`. Il resolver ora
  riempie `ClipReference.DurationUS` e cappa solo la finestra stimata se il
  parlato supera la clip; un taglio esplicito resta fail-closed
  (`clipVisualWindowUS`, `PrepareClipAudioAssets`).
