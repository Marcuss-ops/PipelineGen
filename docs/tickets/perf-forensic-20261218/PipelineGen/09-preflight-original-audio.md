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

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/123
