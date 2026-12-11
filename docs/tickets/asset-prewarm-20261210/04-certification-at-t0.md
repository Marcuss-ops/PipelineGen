# 04 — Certificazione a t=0: `certify_video`

**Stato:** implementata nel Master/Worker canonico (`origin/main`, commit
`a8a3e1dc`). Il 77 la usa per le sorgenti obbligatorie; non è più un lavoro
residuo lato Master.

## Perché il vecchio piano è superato

La prima versione di questo ticket proponeva un job interno
`asset.certify.v1` per eseguire `video.source.certify.v1` fuori dal DAG del
render. Il Master canonico ha invece aggiunto `certify_video` direttamente al
prewarm: il worker esegue l'executor sugli stessi byte che ha appena scaricato e
restituisce il certificato sul lifecycle stream. Non serve un job, non serve una
seconda tabella, non serve un secondo scheduler.

## Flusso

```text
Producer 77
  POST /assets/prewarm
    asset: {sha256, drive_file_id|source_uri, size_bytes, kind:"video",
            certify_video:true}
        │
        ▼
Master 51
  • BuildStandaloneVideoSourceCertification(source)
  • HasVideoSourceCertificate(sha256, revision)
      ├─ già presente → nessuna certificazione accodata
      └─ assente      → CertificationRequestJSON nel messaggio AssetPrewarm
        │
        ▼
Worker 57
  • resolve/download + verifica SHA
  • video.source.certify.v1 sugli stessi byte
  • dedup concorrente per (sha256, revision)
  • certificato sul lifecycle stream
        │
        ▼
Master 51
  • valida il certificato
  • registra nello stesso registry usato da PREPARE/FINALIZE
        │
        ▼
PREPARE/FINALIZE
  • EnrichPlanWithSourceCertificates trova il certificato
  • nessun probe duplicato per quella sorgente
```

## Cosa manda il 77

| Asset | `certify_video` | Motivo |
| --- | --- | --- |
| intro/outro | **sì** | sorgente obbligatoria: se è rotta, meglio scoprirlo durante l'LLM |
| stock binding esplicito | **sì** | l'utente lo ha scelto: è obbligatorio |
| stock pool | no | candidato speculativo; certificare 200 clip costerebbe più di quanto risparmia |
| overlay renderizzato | no | è già un artifact certificato dal renderer |

Le immagini, BGM e SFX non vengono inviati: sono consumati localmente o già
mixati nell'audio master.

## Fail-fast: cosa è garantito e cosa no

Garantito:

- una sorgente obbligatoria rotta fallisce durante il prewarm e il Master
  registra l'evidenza sul lifecycle;
- il certificato valido viene riusato da PREPARE/FINALIZE;
- il 77 non attende: la generazione continua.

Non garantito:

- il 77 non riceve un errore sincrono dal `202`;
- non esiste un endpoint di stato per `request_id`;
- un errore di certificazione non interrompe automaticamente il run. Il gate
  autorevole resta PREPARE/FINALIZE, che rifà la validazione se il certificato
  non è disponibile.

Un fail-fast sincrono richiederebbe una proiezione di stato per `request_id` o
un canale di errore verso il Producer: è un follow-up separato, non necessario
per il guadagno di latenza.

## Canary consigliato

1. Scegliere una sorgente video con SHA e size noti.
2. Inviare una richiesta prewarm con `certify_video: true`.
3. Verificare nei log del Master:
   - `certifications_queued: 1` nella risposta `202`;
   - evento di certificazione sul lifecycle;
   - nessun job creato.
4. Verificare nel registry che `(sha256, preparation revision)` sia presente.
5. Inviare lo stesso asset: `certifications_queued` deve essere `0`.
6. Lanciare un final job che usa quella sorgente e verificare che il piano non
   generi un secondo task di certificazione per la stessa identità.

## Rollback

- `VELOX_ASSET_PREWARM=off` sul 77: nessuna certificazione anticipata.
- Il percorso PREPARE/FINALIZE continua a certificare come prima.
- I certificati già scritti sono immutabili e validi; non vanno cancellati.
