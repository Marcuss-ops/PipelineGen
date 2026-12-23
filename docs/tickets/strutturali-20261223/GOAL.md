# Wave ST — Quattro problemi strutturali della pipeline · 2026-12-23

**Obiettivo:** eliminare in modo strutturale i quattro colli di bottiglia misurati sui job
`script.generate` delle ultime 48 ore, non con workaround operativi:

1. **ST-01 — Coda longform**: 84–96% del tempo dei job è attesa dietro la lane heavy a 2 slot,
   anche per job `source_text_verbatim=true` che non chiamano il text model.
2. **ST-02 — Final job remoto**: il Master remoto aggiunge ~15 min per video (coda 10 min +
   handoff/download) anche per piani clip-only già certificati localmente.
3. **ST-03 — Preflight ≠ runtime**: payload validati in 1 s e falliti dopo TTS/audio compile
   (copertura clip primaria, `duration_ms=0` nelle code post-segmento).
4. **ST-04 — Grasso render**: render duplicati dello stesso clip/window/caption nelle code
   fixed-media e concorrenza non allineata alla configurazione.

**Regola di chiusura:** ogni ticket dichiara (1) file toccati, (2) comando di verifica,
(3) risultato. Le voci live restano `[ ]` finché non c'è un job reale sul binario deployato.

**Vincoli rispettati:** nessun default di produzione cambiato (finalization.mode=remote,
lane longform a 2), nessun servizio riavviato, nessun job in esecuzione toccato.

[Indice wave](00-INDEX.md)
