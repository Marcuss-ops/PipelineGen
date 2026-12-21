# RJ-04 — Definire la policy per la ricevuta audio quando il sorgente è muto

**Stato:** FAIL-CLOSED GIÀ PRESENTE; RITENTI TERMINALI CORRETTI IN RJ-01  
**Priorità:** P1  
**Area:** estrazione clip, trasformazione audio e ricevute  
**Job:** `job_1797785548734985122_68b781ee`; collegato [RJ-01](01-partial-success-retry.md).

## Problema

Due segmenti di `yt_kbEsGCbQGhM` falliscono con:

```text
COPYRIGHT_RECEIPT_AUDIO: status="unavailable_no_audio" applied=false, want applied
```

Il payload richiede `old_tv_audio=true`, ma la sorgente o la finestra non contiene una traccia audio utilizzabile. Il worker non può certificare il filtro. Il fallimento viene ritentato benché l’item sia `retryable=false`. Il report Lil Durk dice che spostare le finestre e inviare una revisione successiva ha funzionato; va verificato se le nuove finestre contengono audio originale o se il percorso ha ammesso un’eccezione.

## File da controllare

- `internal/kernel/media/exec_types.go`: validazione della transform receipt.
- `internal/platform/media/rustexec/copyright_receipt_test.go`: receipt senza audio.
- `internal/capabilities/youtube/usecase/extraction_fanout.go`: errore per item e trasporto receipt.
- Preflight/generatore clip: controllo traccia audio prima dell’invio.

## Modifica richiesta, passo per passo

1. Nel preflight misurare presenza, durata e copertura della traccia audio. Con `keep_audio=true`, verificare l’intersezione con l’intero intervallo o una policy esplicita per tratti muti.

2. Separare: audio presente e filtro applicato; sorgente naturalmente senza audio; audio atteso ma perso/corrotto durante download/taglio. Questi stati non devono condividere codice né messaggio.

3. Se il filtro è obbligatorio, respingere in preflight un segmento muto e proporre una finestra vicina con parlato. Mostrare il cambio di intervallo e non sceglierlo silenziosamente.

4. Se policy e prodotto ammettono una sorgente muta, rappresentarla come `not_applicable_source_silent` e attestare “non applicabile”, senza dichiarare che il filtro sia stato eseguito. Confermare la policy prima di implementare questo ramo.

5. Legare la receipt a hash byte, intervallo, indice stream e versione trasformazione. Il verificatore finale deve confrontarla con sorgente e segmento identici.

6. Restituire un failure code terminale `source_audio_absent`; preservare gli item validi del job e non ritentare quelli muti. Dopo correzione, registrare una nuova revisione della finestra.

## Test richiesti

- Video senza stream audio e `old_tv_audio=true`: preflight rifiuta con asset e finestra.
- Stream presente ma finestra silenziosa: distinguere stream da segnale e seguire la policy concordata.
- Audio presente: receipt `applied=true`, SHA e intervallo corrispondono ai byte prodotti.
- Audio perso dopo download: errore separato, retry consentito solo se il nuovo download può correggerlo.
- Job misto con due segmenti muti: segmenti validi non vengono ricaricati o consegnati due volte.

## Criteri di chiusura

- [ ] Il contratto chiarisce se la sorgente muta è ammessa nel batch copyright.
- [ ] Il preflight intercetta il caso prima della trasformazione.
- [ ] Receipt distingue `applied`, `not applicable` ed errore di processamento.
- [ ] Errori non recuperabili non consumano retry.
