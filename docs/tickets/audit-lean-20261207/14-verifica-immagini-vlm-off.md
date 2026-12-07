# 14 — Immagini entità accettate a 0,75 fisso quando il VLM è spento

**Data:** 2026-12-07
**Priorità:** P2 (difetto silenzioso: video SUCCEEDED con immagine sbagliata)
**Area:** `refactored/internal/capabilities/scripts/vidrush/entity_image_resolver.go`
**Impatto:** nessuna verifica visiva nel percorso di serving; il punteggio
0,75 è una soglia, non una misura.
**Stato:** RINVIATO (2026-12-07) — non implementato di proposito: richiede una
decisione di prodotto/ML (modello di embedding e immagini di riferimento) e una
coda offline che oggi non esistono. Vedi “Perché resta com'è”.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

```go
if s.mode == EntityImageVLMOff || s.vlm == nil {
    // No vision model runs in the serving path: it is too slow
    // (~20s per candidate) ...
    reason := "deterministic identity verification confirmed (vlm disabled)"
    for i := range out {
        acceptDeterministically(&out[i], 0.75, reason)
    }
    return out, nil
}
```

Con `vlm` spento o non configurato, ogni candidato che supera il prefilter
deterministico (identità PERSON, accordo fonte/nome, scarto fonti rumorose,
veto thumbnail video) viene accettato con `semantic_score = 0.75` e
`QualityReason` "deterministic identity verification confirmed". Non c'è
controllo che la persona nell'immagine sia davvero quella richiesta.

L'audit cita il caso della "foto della sorella": è coerente con questo
comportamento. Il test `entity_image_optional_vlm_test.go` **pinna** 0,75,
quindi è una scelta deliberata, non un bug nascosto — ma resta un rischio
non misurato.

## Causa

Il VLM è troppo lento (~20 s/candidato) per il percorso sincrono, quindi è
stato escluso. Il prefilter deterministico è stato promosso a verdetto
finale senza una verifica visiva alternativa e senza segnalare l'immagine
come "non verificata" nell'output.

## Fix

1. **Verifica offline/asincrona**, fuori dal percorso critico: coda
   `image.verify` che esegue face-count, OCR del nome e confronto embedding
   (ArcFace o simile) contro il riferimento dell'entità.
2. **Non cambiare il punteggio in modo silenzioso**: il risultato deve
   riportare `image_verification: verified | unverified | rejected` e la
   motivazione. Un video può restare `SUCCEEDED`, ma il report deve dire
   quali immagini non sono state verificate.
3. **Alert**: rapporto giornaliero delle immagini accettate senza verifica,
   per entità e per video.
4. **Soglia**: 0,75 resta solo per fonti considerate affidabili
   (`trusted source`); per le altre il default è `unverified`.
5. **Test**: un'immagine di una persona diversa ma con nome nel filename non
   deve essere marcata `verified`.

## Perché resta com'è (2026-12-07)

Il comportamento è **dichiarato e pinnato**, non un bug nascosto: il test
`entity_image_optional_vlm_test.go` verifica il 0,75 e il commento nel resolver
spiega che il VLM (~20 s/candidato) è escluso dal percorso sincrono. Non è una
verifica visiva mancata per distrazione: è il compromesso scelto per non
bloccare il serving.

Un fix corretto richiede tre cose che **oggi non esistono e non sono decise**:

1. un modello di embedding (ArcFace o simile) e un'immagine di riferimento per
   ogni entità;
2. una coda offline `image.verify` con storage e retry propri;
3. un contratto di output `image_verification: verified|unverified|rejected`,
   che cambia il risultato e i report consumati a valle.

Senza queste tre, “implementare il ticket” significherebbe scegliere un modello
a caso, scrivere una coda che nessuno esegue e cambiare la selezione immagini
di tutti i video senza una misura. Sarebbe codice non validato che sembra
chiuso: esattamente il lavoro inutile da evitare. Per questo il ticket resta
aperto come **decisione**, non come task di codice.

**Quando riaprirlo:** quando esiste una scelta approvata su modello/reference
oppure quando un video reale esce con un'immagine sbagliata (il caso “foto
della sorella” va confermato con l'output, non dedotto).

**Interim possibile ma non fatto:** esporre `unverified` senza cambiare la
selezione. Anche questo tocca il contratto di output, quindi attende la stessa
decisione; non è stato aggiunto un campo che nessuno consuma.

## Criteri di accettazione

- Ogni video `SUCCEEDED` ha un report immagini con stato per scena.
- Le immagini non verificate sono contate e visibili, non silenziose.
- Nessun `0.75` come unico segnale di qualità nell'output.

Tutti e tre dipendono dalla decisione sopra: non sono verificabili finché non
esistono `image_verification` e la coda.

## Verifica

- Generare un payload con un'entità e un'immagine volutamente errata;
  controllare `image_verification: rejected/unverified`.
- `SELECT count(*) FROM image_verification WHERE status='unverified'` nel
  report giornaliero.
