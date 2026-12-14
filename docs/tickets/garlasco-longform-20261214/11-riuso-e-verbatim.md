# Misurare riuso di render, TTS e assenza di generazione Gemma

**Stato** — APERTO — evidenza parziale e misure da separare  
**Priorità** — P1

## Evidenza

Nel tentativo lungo Impronta si osservano 34 scene TTS generate, zero cache hit TTS DB e un hit nel prefetch audio. Questi contatori non quantificano riuso, trasferimento o costo dei render. Il [test verbatim](../../../internal/capabilities/scripts/runner_source_text_verbatim_test.go) verifica che la generazione di testo delle scene salta il generatore, anche con un modello dichiarato.

## Correzione

1. Per job e scena raccogliere separatamente cache sorgente, cache TTS, localizzazione/render, preparazione Master, assemblaggio e upload. Usare contatori e tempi persistiti in `TIMING` e `run_observability`, con motivi di miss e byte trasferiti. Confrontare esecuzione iniziale e ripresa sullo stesso manifest.
2. Verificare le chiavi di riuso a ogni stadio. Cambio del pitch invalida l’audio dipendente. Cambio del testo o della finestra ricrea solo gli artefatti che dipendono da quei dati. Mantieni sorgente e render compatibili quando digest, taglio, stile, lingua e versione del renderer coincidono. Usare `force_refresh` solo quando serve ricostruire l’artefatto interessato e verificare dove il flag si propaga.
3. Registrare la provenienza del testo per scena e chiamate al generatore. Nel flusso verbatim controllare separatamente eventuali chiamate per altre attività, come arricchimenti. Provare e2b/e4b solo come benchmark per scene effettivamente generate, con vincoli di qualità.

## Prova di chiusura

Retry identico con hit documentati, variante pitch-only e variante con un solo cambio di clip. Conteggi corrispondenti ai render eseguiti, byte trasferiti e sintesi rifatte. Verbatim con zero invocazioni al generatore di testo delle scene e output identico a testo consegnato. Riprendere il lavoro già tracciato in [perf-waste 05](../perf-waste-20261214/05-metrica-riuso-render-non-raccolta.md) e [perf-waste 08](../perf-waste-20261214/08-fase-script-gemma-somma-parallela.md).
