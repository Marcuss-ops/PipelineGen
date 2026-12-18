# 07 — [P2] Worker 57: slot separati, output persistente, recovery

**Server:** Worker 57. **Priorità:** P2. **Data:** 2026-12-18. **Correlati:** 05-async-drive-delivery (stati ASSEMBLED/DELIVERING), 01-preparation-lease.

## Problema

Worker 57 lavora bene (assembly medio 17,3 s nel report): non va toccato pesantemente né duplicato. I punti deboli residui sono organizzativi, non di velocità: slot di assembly e consegna coincidono, file temporanei e output vivono su percorsi effimeri, e un riavvio del processo può perdere il lavoro dell'ultima ora.

## Interventi (in ordine)

1. **Slot separati:** slot di assembly (FFmpeg) e slot di consegna (upload) distinti e contati separatamente; un upload lento non blocca un assembly. Coordinati dal Master via ticket 05.
2. **Output persistente e riutilizzabile:** l'output verificato viene registrato (percorso, SHA-256, dimensione) in uno store locale durevole; un riavvio del processo lo ritrova e ripropone al Master senza ri-assembly.
3. **Nessuna ricodifica nascosta:** audit della riga FFmpeg effettiva in CI: stream copy sui segmenti, nessun filtro che implichi re-encode silenzioso. Il fingerprint deve combaciare con quanto dichiarato in capabilities (ticket 04).
4. **Pulizia post-consegna:** i file temporanei si cancellano solo dopo `DELIVERED` verificato (o dopo TTL di sicurezza); mai prima, mai "best effort" a fine assembly.
5. **Recovery dopo riavvio:** all'avvio, il worker riconcilia col Master i job che lo vedono come owner (fencing token, ticket 01): job in ASSEMBLING con lease viva → riprendere se l'output esiste, altrimenti rilasciare; job in DELIVERING → riprendere l'outbox.
6. **Limiti configurabili:** disco (soglia di refusal, non di crash) e rete (banda massima dedicata alla consegna) come configurazione, con metriche.
7. **Concorrenza di assembly adattata all'I/O reale:** misurare prima (NVENC vs disk), poi fissare; non aumentare il numero di worker finché Master 51 resta il collo di bottiglia.

## Test obbligatori

- Riavvio del processo tra ASSEMBLED e DELIVERED: l'output viene ritrovato, la consegna riprende, zero ri-assembly.
- Disco pieno: il worker rifiuta nuovi job con motivo chiaro, i job in corso completano.
- Audit FFmpeg: zero re-encode su un piano interamente copy-eligible.

## Accettazione

- Zero perdite di output su riavvio (chaos test ripetuto).
- Nessun regression dell'assembly medio (17,3 s) dopo le modifiche.

## Tracciamento

Ticket locale; da aprire sul repo del Worker (se separato) o del Master. Nessun ticket Producer corrispondente: lato 57 non era coperto dall'indice dei 23.
