# SG-09 — Generare i payload da un profilo editoriale esplicito

**Stato:** APERTO

**Priorità:** P1

**Area:** Contratto e generatore

**Dipendenze per la chiusura:** [SG-03](03-gruppi-clip.md), [SG-05](05-fonti-episodio.md), [SG-06](06-stock.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 24453, 29097, 39215–39339 e 44409–45611

## Problema e riproduzione

Nella sessione il formato è passato da clip e raccordi a solo stock, poi a narrazione lunga e infine a gruppi di clip. Per accettare un epilogo di 11 minuti è servito cambiare il limite globale da 6–9 a 10–15 minuti nel commit 63d635ef3. I JSON locali v15 dichiarano 10–50 minuti totali e stock disabilitato. Questa configurazione non prova che l’operatore abbia approvato le modifiche.

## Dove intervenire

- [`generation_envelope.go`](../../../internal/kernel/script/generation_envelope.go)
- [`generation_validation.go`](../../../internal/kernel/script/generation_validation.go)
- [`editorial_budget.go`](../../../internal/capabilities/scripts/payloadcheck/editorial_budget.go)
- [`editorial_budget.go`](../../../internal/capabilities/scripts/audio/editorial_budget.go)
- [`builder.go`](../../../internal/capabilities/scripts/builder.go)
- [`script-generate-payload-schema.md`](../../../docs/operations/script-generate-payload-schema.md)

## Soluzione passo per passo

1. Definire nel contratto Go un profilo versionato con durata totale, numero di intro, dimensione massima dei gruppi, durata di audio originale, numero minimo di posizioni, durata dell’epilogo, modalità visiva, lingua, voce e sottotitoli. Distinguere i limiti tecnici dalle preferenze editoriali.

2. Rappresentare il formato richiesto con 3–6 clip iniziali, un breve raccordo per gruppo da 1–4 estratti, audio originale e un solo epilogo conclusivo da 10–15 minuti. Rendere esplicite le differenze fra episodi. L’eventuale deroga oltre 40 minuti per i primi due casi non si estende all’intera serie.

3. Risolvere il profilo una volta all’ingresso e salvarne versione e valori nella richiesta durevole. Per richieste precedenti conservare il comportamento documentato e testarlo. Il replay deve usare i parametri salvati.

4. Costruire il payload da strutture tipizzate e fonti autorizzate, senza clonare un episodio completo. Usare un ingresso comune per CLI e generazione in serie. Mostrare le differenze rispetto alla versione approvata prima dell’invio.

5. Vincolare esplicitamente le deroghe a singolo episodio, campo, motivo e revisione. Bloccare la sostituzione silenziosa di stock, lingua, durata, epilogo o sottotitoli. Aggiornare schema, esempi e validatori insieme.

## Prove da aggiungere

- Generare due episodi con stessa struttura ma fonti, cartelle e lingue diverse. Nessun ID o testo del primo deve passare al secondo.
- Provare 2, 3, 6 e 7 intro, cinque clip nello stesso gruppo, doppio epilogo, epilogo nel corpo e limite di durata incompatibile.
- Verificare che un aggiornamento del profilo non cambi un job già accettato. Confrontare fixture vecchie e nuove.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/kernel/script ./internal/capabilities/scripts/{payloadcheck,audio} ./internal/capabilities/script -count=1
```

## Criteri di chiusura

- [ ] Il formato si configura per episodio senza modificare costanti globali a ogni richiesta.
- [ ] Il riepilogo espone tutti i valori effettivi e le deroghe.
- [ ] Lo stesso input genera lo stesso piano e lo stesso insieme di fonti.
