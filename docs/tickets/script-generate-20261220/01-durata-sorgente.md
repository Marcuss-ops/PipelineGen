# SG-01 — Separare la durata fisica dal taglio nelle intro

**Stato:** IMPLEMENTATO E DEPLOYATO · revisione `2a4f0f758`; canarino funzionale ancora aperto

**Priorità:** P0

**Area:** Render localizzato

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Sessione, righe 48325–50822 · riprodotto localmente in Go

## Problema e riproduzione

I dati locali delle cinque intro Villa riportano 336 frame a 24 fps, audio e video di 14.000 ms. La proiezione di una sezione fissa può creare un riferimento con gli estremi del taglio e durata fisica sconosciuta. In `LocalizedRenderUnitClipFields` il ripiego calcola fine meno inizio. Il runner usa il risultato sia per `ClipDurationMS` sia per `MaxDurationMS`. Il validatore confronta quindi una posizione assoluta con una lunghezza relativa.

Con inizio a 1.000 ms ho riprodotto questi valori passando da `FixedMediaClipProjection`, `RenderUnitsForScene` e dal validatore reale. La quarta riga simula la v15 in locale.

| Fine richiesta in ms | Durata scambiata per quella fisica | Esito attuale |
|---:|---:|---|
| 14.000 | 13.000 | rifiuto |
| 13.000 | 12.000 | rifiuto |
| 12.000 | 11.000 | rifiuto |
| 11.000 | 10.000 | rifiuto |

## Dove intervenire

- [`builder.go`](../../../internal/capabilities/scripts/builder.go)
- [`scene_bindings.go`](../../../internal/capabilities/scripts/workunits/scene_bindings.go)
- [`render_units.go`](../../../internal/capabilities/scripts/renderunits/render_units.go)
- [`runner_fixed_render.go`](../../../internal/capabilities/scripts/runner_fixed_render.go)
- [`runner_localized_render.go`](../../../internal/capabilities/scripts/runner_localized_render.go)
- [`localized_render_request.go`](../../../internal/app/wiring/localizedrender/localized_render_request.go)

## Soluzione passo per passo

1. Portare la riproduzione in un test permanente del pacchetto localizedrender. Usare cinque ID distinti e verificare anche il singolo riferimento privo di durata fisica.

2. Definire gli estremi nel tempo locale del file. Per un taglio esplicito calcolare la lunghezza come fine meno inizio. Per fine omessa risolvere la fine del file misurato, senza sommare di nuovo l’offset.

3. Eliminare da entrambi gli helper di renderunits il ripiego sulla finestra o sulla durata aggregata della scena per determinare la durata fisica. Conservare l’informazione sulla provenienza della misura. Se manca, usare il certificato dell’asset corrente prima del controllo definitivo.

4. In launchFixedMediaRenders propagare separatamente il limite di riproduzione e la durata certificata. Verificare che ID e SHA coincidano con il certificato usato da sealFrameGateReceipt. Se la misura è ignota richiederla, evitando di ammettere il job finale con il solo valore zero.

5. Mantenere il controllo del limite fisico nel validatore. Includere inizio, fine, durata fisica e origine della misura nell’errore. Rimuovere dal generatore locale la sottrazione progressiva di secondi soltanto dopo il test di regressione.

## Prove da aggiungere

- Con 14.000 ms certificati accettare tutte le righe e respingere 15.000 ms con LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP.
- Provare inizio zero, fine omessa con offset, finestra vuota esplicita, certificato obsoleto, intro multipla, outro e voce con finestra stimata.
- Confrontare il numero di frame programmati con il taglio richiesto. Da 1 a 14 secondi a 24 fps sono 312 frame.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/scripts/{workunits,renderunits} ./internal/app/wiring/localizedrender -count=1
go test ./internal/capabilities/scripts -run 'FixedMedia|LocalizedRender|FrameGate' -count=1
```

## Stato dell’implementazione

Il 20 dicembre è stato rimosso il ripiego che trattava gli estremi del taglio e la durata della scena come durata fisica della clip. Aggiunto il test TestLocalizedRenderUnitClipFieldsDoesNotTreatFixedWindowAsPhysicalDuration. I pacchetti renderunits e localizedrender passano.

Resta da rilasciare il fix sul servizio e da verificare l’intro del video Villa con un preflight e un job aggiornati. Il ticket non è chiudibile finché il canarino non prova che il renderer accetta la finestra di 10 secondi su una sorgente da 14 e rifiuta davvero un intervallo oltre la sorgente.

## Criteri di chiusura

- [x] Il test permanente verifica che un taglio sconosciuto non diventi durata fisica.
- [x] La durata fisica certificata resta disponibile quando è presente.
- [ ] Nessuna delle cinque intro richiede un accorciamento artificiale.
- [ ] Un vero sforamento continua a bloccare il rendering.
- [ ] Il servizio rilasciato completa il canarino Villa e la consegna finale.
