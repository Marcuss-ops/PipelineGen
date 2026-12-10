# 22 — B5: Drive Stream Relay perde l'offset progressivo (pass-by-value)

**Stato:** fatto; richiede deploy del DataServer.

## Sintomo

Il relay resumable verso Drive falliva a ogni chunk successivo al primo, poi
`DriveProvider.Deliver` ricaricava l'intero MP4 da zero. Su un master lungo
questo annulla l'intero vantaggio del relay.

## Causa

`VeloxEditiingg/DataServer/internal/deliveries/providers/drive_stream_relay.go`
(funzione `sendChunk`, riga ~249) riceveva `session deliveryrelay.Session` per
valore. Alla fine aggiornava:

```go
session.NextOffset, session.InFlight = next, false
session.State, session.RemoteID, session.RemoteURL = state, remoteID, remoteURL
```

ma erano aggiornamenti alla **copia locale**. Il chiamante ripartiva dal vecchio
`NextOffset`, Drive rifiutava il `Content-Range`, il relay falliva e il provider
ricadeva sull'upload completo.

## Fix applicato

- Firma: `sendChunk(ctx, session *deliveryrelay.Session, ...)`.
- I due chiamanti (`RelayAvailableChunks`, `CompleteRelay`) passano `&session`.
- `MarkInFlight` e `SaveProgress`ricevono `*session` (dereferenziazione), così
  il cursore persistito e quello in memoria restano allineati.
- Commento sulla funzione che spiega il contratto del cursore.

## Verifica

```bash
cd VeloxEditiingg/DataServer && go build ./... && \
  go test ./internal/deliveries/providers/
```

Aggiungere (se non esiste) un test di due chunk che verifica
`NextOffset == size(chunk1)+size(chunk2)` dopo due `sendChunk`. Il fake Drive
deve rifiutare un `Content-Range` non contiguo: è l'asserzione che avrebbe
catturato il bug.

## Deploy

Il relay è nel Master: rebuild e restart del DataServer. Verificare su un
delivery reale che i log mostrino offset crescenti e che non compaia un secondo
`InitiateRelaySession` per lo stesso artefatto.

## Rollback

Ripristinare la firma per valore. Non consigliato: il percorso per valore è
funzionalmente rotto per qualunque upload > 1 chunk.
