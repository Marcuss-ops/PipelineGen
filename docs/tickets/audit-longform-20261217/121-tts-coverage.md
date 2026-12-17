# [P0] Regressione preflight verde: pianificare cap-* sul TTS reale prima del render

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#121](https://github.com/Marcuss-ops/PipelineGen/issues/121)

## Evidenza
Un batch di 12 longform è passato al preflight ma è fallito in RENDERING_VIDEO con `LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP`. Raccordi di 10–12 s su clip da 10–15 s; sostituzione con clip 15–20 s e riduzione a 13–15 parole è un workaround, non prova di risoluzione. In `internal/capabilities/script/handler_preflight_visual_coverage.go` il controllo usa 180 WPM (limite inferiore) e salta i binding stock; `internal/app/wiring/localizedrender/localized_render_request.go` rifiuta l'overrun. Collegato a docs/tickets/garlasco-longform-20261214/12-preflight-runtime.md e garlasco-risoluzione-20261215/02-budget-editoriale-e-outro.md.
## Implementazione
1. Riprodurre il payload minimizzato con una clip di durata fisica nota, finestra non-zero e TTS più lungo della copertura; salvare il trace della normalizzazione fino al localized request. Verificare che il guard post-TTS non venga bypassato per cap/placement riusato.
2. Esporre copertura effettiva per placement (frame certificati, source_in/out, rate, margine) e una stima prudenziale per profilo/lingua; se stima incerta classificare `requires_tts_measurement`, non verde definitivo.
3. Appena il TTS viene sintetizzato, misurare la durata dell'artifact effettivo e bloccare TUTTO il fan-out prima di consumare GPU se non coperto. Una sola funzione di validazione condivisa, senza clamp cieco o tolleranze aumentate. Consentire split o stock certificato solo se policy esplicita, senza tagliare audio/parole.
4. Persistenza piano e fingerprint di TTS, clip, finestra e fps; invalidare solo scene dipendenti. Errore strutturato con scene_id, required_ms, available_frames, proposta e classe deterministica.
## Test/chiusura
`go test ./internal/capabilities/script/... ./internal/app/wiring/localizedrender/... -count=1`; fixture TTS più lungo, start offset, frame limite, stock, cache e retry. Canarino con 12 payload in preflight e almeno un longform completo con confronto durata del master, scene e MP4 pubblicato. Ripetere tutti i 12 prima di chiudere; non basta RUNNING 60%.
