# Audio originale senza asset nel piano canonico

**Stato** — APERTO — riprodotto  
**Priorità** — P0

## Evidenza

Pedali r6–r9 falliscono in `COMPILING_AUDIO` su `hook-01 clip audio asset is missing`. Impronta r2 riproduce l’errore su `scene-intro`. Revisione Stasi mostra anche `fixed media lacks a valid original-audio or silence policy`. Il [compilatore canonico](../../../internal/capabilities/scripts/audio/canonical_timeline.go) vede una scena che richiede audio originale, mentre il binding corrispondente è assente.

## Correzione

1. Ricostruire payload, scena materializzata e binding audio per gli stessi ID. Verificare il mapping in normalizzazione, nella preparazione degli asset e dopo il resume. La presenza di `clip_ids` in una scena narrata può descrivere solo il video di supporto.
2. Rendere esplicite le modalità original audio, silenzio e narrazione nel contratto normalizzato e condividere la decisione fra preparazione, compilatore e renderer. Usare il blocco intro per estratti di apertura e il contratto per fixed media quando l’estratto va nel corpo.
3. Prima del TTS rifiutare combinazioni prive di policy o binding risolvibile. Stampare scena, asset, lingua e motivo tipizzato. Una clip deliberatamente muta deve avere una policy esplicita.

## Prova di chiusura

Riprodurre r7 e Impronta r2 con fixture mantenendo gli ID. Il payload incoerente fallisce prima del lavoro costoso. Una scena narrata con lo stesso riferimento visuale usa il TTS. La versione fixed con audio originale conserva il proprio parlato e i cue. Ripetere dopo resume e con una clip senza traccia audio.
