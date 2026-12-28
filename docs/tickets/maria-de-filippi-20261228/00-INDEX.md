# Maria De Filippi · revisione editoriale R5 e R6

**Stato:** APERTO · **Priorità:** P0 · **Area:** script.generate e overlay

[Indice generale](../00-INDEX.md) · [Ticket canary e storia delle revisioni](../2026-12-28-maria-de-filippi-script-generate-runtime-canary.md)

Entrambi i video sono da correggere. R5 è la versione con la frase «Pubblico Divennero Presto Evidenti». R6 mostra anche una seconda mappa errata. R7 non è stata renderizzata. Le prove provengono dai risultati dei job e dai file MP4 locali. Gli interventi sono proposte e i casi di accettazione restano da eseguire.

| Scheda | Priorità | Difetto | Revisioni |
|---|---|---|---|
| [MD-01](MD-01.md) | P0 | Pavia risolta nelle Filippine | R5 R6 |
| [MD-02](MD-02.md) | P0 | Titoli di programmi trasformati in località | R6 |
| [MD-03](MD-03.md) | P1 | Doppia presentazione di Maria e del cognome | R5 |
| [MD-04](MD-04.md) | P1 | Frammenti di frase promossi a titolo | R5 |
| [MD-05](MD-05.md) | P1 | Font diversi tra frasi, didascalie e catene | R5 R6 |
| [MD-06](MD-06.md) | P1 | Frasi brevi assenti e limite zero interpretato in modo incoerente | R5 R6 |
| [MD-07](MD-07.md) | P1 | Nessuna frase importante autonoma dopo la rimozione dei titoli | R5 R6 |
| [MD-08](MD-08.md) | P1 | Il report classifica 14 entità come ricerche immagini vuote | R6 |
| [MD-09](MD-09.md) | P0 | Un solo ritratto ripetuto in tutto il video | R5 R6 |
| [MD-10](MD-10.md) | P1 | Date e numeri estratti con parole estranee | R6 |
| [MD-11](MD-11.md) | P0 | Le due direttive esatte non governano gli eventi visibili | R5 R6 |
| [MD-12](MD-12.md) | P1 | Catena cronologica fra eventi sbagliati | R6 |
| [MD-13](MD-13.md) | P0 | Successo tecnico senza conformità editoriale | R5 R6 |

## Riproduzione senza nuovi invii

| Revisione | Job | MP4 locale in ops/jobs/maria-de-filippi-runtime-canary-20261228 |
|---|---|---|
| R5 | `job_1798455172935257706_c0c99134` | `maria-de-filippi-runtime-final.mp4` |
| R6 | `job_1798456503010162857_afbdaf12` | `maria-de-filippi-runtime-r6.mp4` |

Dalla radice di PipelineGen, usare uno dei due ID. La proiezione ricorsiva mostra anche le voci sotto le chain. Per contare le occorrenze escludere i contenitori e distinguere gli ID ripetuti dai digest distinti.

```bash
scripts/with-velox-auth bash -c '
  curl -fsS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/$1/full"
' _ job_1798456503010162857_afbdaf12 | jq '.result.result |
  {audit: .overlay_audit.planned_by_kind, immagini: .overlay_audit.entity_images.scene_traces,
   piano: [.overlay_plan.items[] | .. | objects | select(.kind != null) |
   {kind,scene_id,start_us,text,entity_caption,motion_id,role:.params.editorial_role,
    font:(.style.font_family // .caption_font_family // .params.font_family),
    pins:.map.pins,sha:[.asset_refs[]?.sha256]}]}'
```

Fotogrammi controllati sui file locali. R5 a 14,5 s mostra il cognome e a 41,7 s il frammento automatico. R6 a 52 s mostra Pavia nelle Filippine e a 315 s Uomini in Argentina. I tempi delle altre grafiche derivano dal piano. Ripetere il controllo sulla nuova revisione usando i nuovi tempi, non quelli di R5 o R6.

## Ordine e responsabilità

1. Implementare prima il rapporto MD-13 in osservazione. Conservare come casi negativi le proiezioni minime dei due job senza testo o credenziali non necessari.
2. Correggere geografia MD-01/02, identità MD-03 e conteggi MD-08 prima di valutare la varietà MD-09. MD-04/06/07 condividono la selezione dei testi, MD-05 va applicato anche dopo le fusioni.
3. Normalizzare gli intervalli in MD-10 prima di vincolare gli eventi MD-11 e la catena MD-12. Attivare il blocco di MD-13 solo per i requisiti espliciti del profilo.
4. Per modifiche Rust usare la build distribuita da BrainRust e registrare versione e digest. Ripetere con lo stesso payload e gli stessi asset prima di cambiare seed. Verificare ogni requisito sul file finale prima di approvarlo.

I riferimenti puntano ai sorgenti locali al 28 dicembre, inclusi cambiamenti non ancora committati. PipelineGen parte da a23d0afaa e BrainRust da 352a244. Le righe sono orientative. Gli estratti identificano il punto ispezionato e non attestano quale binario fosse attivo nel job. I nomi nel pseudocodice descrivono il comportamento proposto. Il vincolo di una sola presentazione e di almeno due foto distinte è una proposta specifica per questo episodio.
