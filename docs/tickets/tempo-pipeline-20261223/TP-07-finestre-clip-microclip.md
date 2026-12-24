# TP-07 · Finestre clip, microclip e gate d'intro: clamp, non rifiuto

**Stato:** PRONTO (codice+test; payload rigenerati)
**Priorità:** P0
**Area:** `internal/kernel/script/clip_window.go`, `internal/kernel/script/fixed_window_validation.go`, `internal/capabilities/script/handler_preflight_editorial.go`, `internal/capabilities/scripts/clips/audio_prepare.go`
**Evidenza:** 23/12: il payload Whack100 dichiarava finestre da 10.000 ms su clip da 3–8 s (microclip) e il preflight rifiutava; una finestra `4,79 s` su clip `4,04 s` ha fatto morire il final job; la richiesta esplicita dell'operatore è «non dobbiamo basarci sulla lunghezza di una clip per inviare un job, una microclip è una scelta editoriale valida».

[Indice della wave](00-INDEX.md) · Correlati: [TP-02](TP-02-stock-bounds-registrazione-preflight.md), [TP-11](TP-11-profilo-editoriale-payload.md), [SG-01](../script-generate-20261220/01-durata-sorgente.md), [SG-02](../script-generate-20261220/02-finestre-audio-video.md)

## Problema

Il preflight trattava ogni discrepanza tra finestra dichiarata e durata certificata come **errore bloccante** (`CLIP_DURATION_MISMATCH`, `FixedSectionWindowErrors`). Una microclip di 2,8 s usata come intro rendeva il job inaccettabile se il payload scriveva `duration_ms: 10000` o `duration_ms: 0` in un post-segmento. Erano tre regole diverse (clip window, fixed section window, editorial slot) a rifiutare, mentre il runtime avrebbe potuto semplicemente prendere i millisecondi disponibili.

Risultato: i tre payload Whack100 non superavano il preflight; si sono perse ore a litigare con un vincolo che non misura la qualità del video.

## Dove intervenire

- [`clip_window.go`](../../../internal/kernel/script/clip_window.go) — `ResolveClipPlaybackWindow` clampa
- [`fixed_window_validation.go`](../../../internal/kernel/script/fixed_window_validation.go) — `FixedSectionWindowWarnings`
- [`handler_preflight_editorial.go`](../../../internal/capabilities/script/handler_preflight_editorial.go) — warning invece di errori, `duration_ms: 0` risolto dal catalogo
- [`audio_prepare.go`](../../../internal/capabilities/scripts/clips/audio_prepare.go) — `ApplyFixedPlaybackWindow` clamp
- [`clip_window_test.go`](../../../internal/kernel/script/clip_window_test.go), [`fixed_window_validation_test.go`](../../../internal/kernel/script/fixed_window_validation_test.go), [`handler_preflight_fixed_windows_test.go`](../../../internal/capabilities/script/handler_preflight_fixed_windows_test.go), [`handler_preflight_test.go`](../../../internal/capabilities/script/handler_preflight_test.go)

## Soluzione passo per passo

1. **`ResolveClipPlaybackWindow` normalizza, non rifiuta.**
   - `start < 0` o `duration < 0` → errore strutturale;
   - `catalog <= 0` → finestra passata così com'è (sarà il gate asset a segnalare la durata mancante, vedi TP-02);
   - `start >= catalog` → usa l'intera sorgente certificata `(0, catalog)`;
   - `duration == 0` → `(start, catalog - start)`;
   - `start + duration > catalog` → `duration = catalog - start`;
   - `FullClip` vero se `start == 0` e la durata copre il catalogo entro tolleranza.
2. **Fixed section / intro / outro / post-segmenti: warning, non errore.** `FixedSectionWindowWarnings` riporta le sezioni il cui window dichiarato non sta nella clip più corta; `collectFixedSectionWindows` li mette in `report.Warnings` con `CLIP_WINDOW_CLAMPED` (dichiarato vs certificato) e lascia passare il job. `duration_ms: 0` nei post-segmenti non è più `CLIP_DURATION_REQUIRED`: si risolve dalla durata certificata.
3. **Runtime coerente col preflight.** `ApplyFixedPlaybackWindow` deve applicare lo stesso clamp: il video finale usa i millisecondi effettivi e l'audio viene tagliato sulla stessa finestra. Il preflight e il builder del final job chiamano la stessa funzione di `clip_window.go`.
4. **Rimuovere il gate minimo arbitrario di 10 s.** Nessun controllo deve rifiutare una clip solo perché è più corta di 10 secondi. La lunghezza entra solo come clamp della finestra; la scelta editoriale (microclip come intro) resta valida. Il documento `docs/operations/script-generate-payload-schema.md` va aggiornato se citava il vecchio minimo.
5. **Segnalare, non nascondere.** Il report di preflight deve mostrare per ogni clip clampata: `asset_id`, `segmento`, `dichiarato_ms`, `certificato_ms`, `effettivo_ms`. Un clamp silenzioso è peggio di un errore.
6. **Non reintrodurre la bidirezionalità stretta.** La vecchia regola "clip intera più corta del catalogo → errore se start_ms == 0" è stata rimossa intenzionalmente: un payload che dichiara 14 s su clip di 17 s viene clampato. Il test `TestScriptPreflightClipWindowIsBidirectional` va riscritto per la nuova semantica (o eliminato).

## Test da aggiungere

- Microclip 2,8 s con finestra dichiarata 10 s in intro → passa, warning `CLIP_WINDOW_CLAMPED`, runtime 2,8 s.
- `duration_ms: 0` in un post-segmento → risolto dalla durata catalogo, nessun errore.
- `start_ms` oltre la durata catalogo → `(0, catalog)`, warning.
- Valori negativi → errore strutturale.
- `ApplyFixedPlaybackWindow` con finestra 9 s su clip 6,486 s → audio e video entrambi a 6,486 s, nessun errore `source window exceeds original audio duration`.
- Envelope completo con intro di microclip → preflight valido, nessun `CLIP_DURATION_MISMATCH`.

```bash
cd refactored
go test ./internal/kernel/script ./internal/capabilities/script ./internal/capabilities/scripts/clips -run 'ClipWindow|FixedWindow|FixedSection|ApplyFixedPlayback' -count=1
```

## Criteri di chiusura

- [ ] Nessun job rifiutato per durata della clip o finestra dichiarata più lunga.
- [ ] Preflight e runtime usano la stessa funzione di risoluzione.
- [ ] Report con clamp visibile e valori effettivi.
- [ ] Payload Whack rigenerati (TP-11) superano il preflight senza errori di finestra.
- [ ] Evidenza live: un video con intro microclip reso e consegnato.

## Non fare

- Non creare un gate "minimo 10 s" da nessuna parte.
- Non far sì che il clamp cambi l'ordine o il testo delle scene: tocca solo la durata sorgente copiata.

## Stato operativo — 2026-12-23

- `ResolveClipPlaybackWindow` clampa alla sorgente certificata (microclip inclusa), `FixedSectionWindowWarnings` produce warning, `collectFixedSectionWindows` non blocca più, `duration_ms:0` risolto dal catalogo, `ApplyFixedPlaybackWindow` coerente.
- Test verdi in `internal/kernel/script` e `internal/capabilities/script` (`ClipWindow`, `FixedWindow`, `handler_preflight_fixed_windows`).
- Payload Whack rigenerati con questo generatore e `payloadlint` verde.
- Resta: un job live con intro microclip reso e consegnato.

**Evidenza live 2026-12-24 (server `d4daf1113`):** i payload Whack rigenerati superano il preflight senza errori di finestra (`…-finaljob-v21` e `whack100_arrested_v23` → `ok:true`; solo warning di sovrascrittura cartella Drive e di overlap narrativo). Resta la consegna live di un video con intro microclip.

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
