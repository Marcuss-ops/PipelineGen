# Misurare riuso di render, TTS e assenza di generazione Gemma

**Stato** — PARZIALE — misure live raccolte; manca il confronto di retry e il contatore Gemma per run
**Priorità** — P1

## Evidenza

Nel tentativo lungo Impronta si osservano 34 scene TTS generate, zero cache hit TTS DB e un hit nel prefetch audio. Questi contatori non quantificano riuso, trasferimento o costo dei render. Il [test verbatim](../../../internal/capabilities/scripts/runner_source_text_verbatim_test.go) verifica che la generazione di testo delle scene salta il generatore, anche con un modello dichiarato.

## Dati già disponibili

Il report del Master del job Impronta 35m consegnato registra 136 segmenti preparati, di cui 64 riusati, 38 derivati e 34 copiati. Indica 430.985.727 byte lavorati e 21.793 ms di download. Il prewarm ha offerto un asset, poi risultato inutilizzato. Questi dati riguardano la preparazione Master e vanno tenuti distinti dai 34 miss della cache TTS osservati in una run precedente.

Sul job Archiviazione clips v2 `job_1797275798582213310_2dc06a92`, i log runtime riportano 52/52 asset di audio prefetch già disponibili, mentre il voiceover ha richiesto e generato 17 scene con 0 hit e 17 miss della cache TTS DB. Il file master consegnato misura 2.189.625 ms. I conteggi sono per stadio e non autorizzano a chiamare “cache hit TTS” il prefetch degli asset audio. Il payload ha `source_text_verbatim: true`; il controllo per-run delle invocazioni LLM non è però esposto nel report del job.

## Correzione

1. Per job e scena raccogliere separatamente cache sorgente, cache TTS, localizzazione/render, preparazione Master, assemblaggio e upload. Usare contatori e tempi persistiti in `TIMING` e `run_observability`, con motivi di miss e byte trasferiti. Confrontare esecuzione iniziale e ripresa sullo stesso manifest.
2. Verificare le chiavi di riuso a ogni stadio. Cambio del pitch invalida l’audio dipendente. Cambio del testo o della finestra ricrea solo gli artefatti che dipendono da quei dati. Mantieni sorgente e render compatibili quando digest, taglio, stile, lingua e versione del renderer coincidono. Usare `force_refresh` solo quando serve ricostruire l’artefatto interessato e verificare dove il flag si propaga.
3. Registrare la provenienza del testo per scena e chiamate al generatore. Nel flusso verbatim controllare separatamente eventuali chiamate per altre attività, come arricchimenti. Provare e2b/e4b solo come benchmark per scene effettivamente generate, con vincoli di qualità.

## Prova di chiusura

Retry identico con hit documentati, variante pitch-only e variante con un solo cambio di clip. Conteggi corrispondenti ai render eseguiti, byte trasferiti e sintesi rifatte. Verbatim con zero invocazioni al generatore di testo delle scene e output identico a testo consegnato. Riprendere il lavoro già tracciato in [perf-waste 05](../perf-waste-20261214/05-metrica-riuso-render-non-raccolta.md) e [perf-waste 08](../perf-waste-20261214/08-fase-script-gemma-somma-parallela.md).
