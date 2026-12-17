# [P0][Integrazione] Contratto final-job copy-only: frame fisici, inventory e retry cross-release

**Stato:** APERTO — verifica di integrazione, non bug localizzato.
**Issue:** [VeloxEditiingg #47](https://github.com/Marcuss-ops/VeloxEditiingg/issues/47)

## Contesto e confini
PipelineGen #124 e #127 documentano due incidenti: final assembly `window_past_source` dopo render completo, e inventory capability non leggibile per timeout. Questo ticket riguarda la certificazione del lato Master/RemoteCodex: non attribuisce al Master la causa senza trace. Il README colloca task DAG, lease, worker inventory e native video engine in questo repo; collegare anche #40 (copy-only production), #37 (capacity), PipelineGen #114 (handoff).
## Procedura
1. Riprodurre il plan minimizzato con source window non allineata al frame, artifact più corto del nominale e 243 frame a 24 fps. Acquisire manifest in ingresso, probe del blob effettivo, task request e decisione copy-only. Usare timebase razionale e limiti fisici half-open, senza arrotondare in avanti.
2. Esporre un contratto di capability/inventory versionato con revisioni Master e worker, timestamp/TTL, codecs e modalità copy-only; distinguere timeout/unreachable da capability davvero mancante. Il consumer deve poter classificare deterministic vs retryable da codice macchina, non da stringa.
3. Validare il piano prima del claim/fan-out; in caso di mismatch riportare artifact identity, frame_count, source_in/out, timebase e requested frame range. Non abilitare local encode come fallback quando vietato. Consentire riparazione della sola final assembly con artifact già validi.
4. Simulare lease expiry, restart, polling 404 e retry per la stessa operation key; verificare dedup tra Master e worker e recupero dei child task. Usare il percorso canonico di rollout con drain e digest, non deploy manuale su worker attivi.
## Test e chiusura
Fixture multi-fps, offset, VFR, frame mancante, oggetto stale, inventory 503/timeout, worker vecchio, lease persa. Test di contratto condiviso con PipelineGen e canarino copy-only su worker reale: hash artifact, frame/PTS finali, nessun job duplicato, retry finale senza re-render. Allegare SHA dei binari e log sanitizzati. Il bug è chiuso solo quando il replay cross-release riproduce e supera il caso storico.
