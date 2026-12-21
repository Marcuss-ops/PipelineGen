# SG-32 · P0 · Avvio Chronon, retry e crash del daemon

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

I 118 task e il SIGSEGV sono riferiti, senza log o dump. La corsia singola è una mitigazione temporanea.

1. Registrare build, GPU e daemon per corsia. Prima di acquisire lavoro richiedere socket raggiungibile, handshake IPC compatibile, inizializzazione GPU e piccolo test di salute. Con socket assente o obsoleto attendere con backoff limitato, senza consumare tentativi dei segmenti. Scaduto il budget segnalare infrastruttura indisponibile.
2. Se il daemon cade sospendere solo quella corsia, conservare primo errore, log e dump con simboli della medesima build. Riconciliare gli output già certificati prima di riprendere le sole unità mancanti. Limitare riavvii automatici e tenere separati crash, errori figli e retry del run come [SG-28](28-contatore-run.md).
3. Riprodurre in ambiente isolato avvio ritardato, socket residuo, crash durante render e riavvio a metà coda. Verificare nessun doppio output. Analizzare stack, driver, memoria e input riproducibile prima di attribuire il crash alla concorrenza.
4. Mantenere una corsia sul canarino finché stabile. Aumentare gradualmente misurando memoria di picco, throughput ed errori. Chiudere il crash solo con causa e regressione documentate.
