# PipelineGen #123 — [P0] Certificare durata audio originale prima di COMPILING_AUDIO

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/123

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:47Z

## Evidenza
Due episodi hanno fallito in COMPILING_AUDIO: finestra 15.000 ms con audio 1.633 ms e finestra 12.000 ms con audio 7.805 ms. Il preflight aveva accettato gli asset; rimuovere una fonte intera evita il caso ma non corregge la classe di errore.
## Implementazione
1. In ingest/probe separare video duration, audio start, audio end e durata decodificata; usare ffprobe e verifica del file/versione effettivamente scaricato, non duration container o catalogo stale. Memorizzare stream facts con hash, sample rate e profilo certificato.
2. Nel preflight per placement con audio originale, intersecare finestra richiesta con copertura audio e video; rifiutare audio assente/troncato salvo policy esplicita per montage muto. Riutilizzare la stessa guardia nel piano audio e al resume; nessun padding silenzioso per clip che deve conservare il parlato.
3. Quarantena del singolo asset/versione con reason `ORIGINAL_AUDIO_WINDOW_EXCEEDS_SOURCE` e percorso di re-onboard/normalizzazione off-runtime. Distinguere deterministic_contract da errori I/O temporanei. Non invalidare altri asset o il TTS.
4. Metriche per audio/video mismatch e ledger con requested/actual duration. Verificare che asset_ready includa le capability richieste e non sia un booleano universale.
## Accettazione
Fixture sintetiche FFmpeg con video 15s/audio 1.633s e video 12s/audio 7.805s, offset audio, AAC priming, audio assente, audio sano; preflight deve bloccare prima del TTS. Test del final audio plan e prova ascolto sui byte MP4. Confrontare con `docs/tickets/garlasco-risoluzione-20261215/03-mix-audio-e-alternanza.md` e `/12-proiezione-audio-finaljob-obsoleta.md`.

---

# 09 — [P0] Certificazione campioni audio originali e finestre fixed prima del render

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report COMPILING_AUDIO_FAILED fixed playback source window beyond original audio; #123 già aperto (15 s su 1,633 s, 12 s su 7,805 s). BrainRust #2 riguarda probe fisico. Durata container/video non basta per audio, silenzio reale diverso da stream assente.
## Implementazione
1. Estendere certificato asset con stream index, source SHA, sample rate/timebase, start PTS, decoded sample count oppure bounds conservativi verificati, codec priming/padding/edit-list, durata audio disponibile, presenza audio. Probe ffprobe più decode mirato/full se metadati insufficienti; cache solo per SHA+version/probe policy.
2. Compilare finestre fixed in sample index a 48 kHz canonico usando conversione razionale deterministica e stessa regola di BrainRust; separare finestra sorgente, timeline, rate e resampling. Verificare [in,out) effettivo dopo offset e priming; non usare min(container,duration) come prova.
3. Gate 1 per finestre note, gate 2 globale post-TTS prima del render per finestre finali. Se source non copre, typed error con expected/actual samples e scene; azioni solo su piano esplicito: sostituire, accorciare timeline approvata, silence bed dichiarato o loop espanso dal planner per BGM. Mai pad/loop automaticamente per nascondere clip audio troppo breve.
4. Pubblicare receipt con plan revision, cert digest e sample range; BrainRust esegue esattamente il piano senza scoprire durata tardiva. Conservare guardia ensure_source e classificarla invariant mismatch; invalidare cache su source mutata.
## Accettazione
- Test MP4 video lungo/audio corto, no audio, AAC priming, start PTS non zero, rate 44,1→48k, ultima frazione sample, VFR video e retry con cache obsoleta; cross-repo fixture e compare PCM sample-accurate.
- E2E ultima scena invalida -> 0 local render e audio compile; piani validi senza fixed playback failure, durata master e A/V sync entro tolleranza certificata. Distinguere errori transitori di accesso.
- Rollback gate in shadow se falsi positivi, non rimuovere protezione runtime; dipende da ticket 07 e BrainRust #2.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/09-preflight-original-audio.md) (branch di documentazione, non produzione).
