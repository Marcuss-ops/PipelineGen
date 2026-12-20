# SG-16 — Scrivere raccordi pertinenti e controllare le ripetizioni

**Stato:** APERTO

**Priorità:** P1

**Area:** Copione e revisione

**Dipendenze per la chiusura:** [SG-05](05-fonti-episodio.md), [SG-09](09-profilo-editoriale.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 33490 e 50110 · verifica dei tre payload locali v15

## Problema e riproduzione

Tutti i 104 raccordi dei tre payload v15 terminano con la stessa frase, 42 per Villa, 38 per Argint e 24 per Subway. Tre raccordi Subway contengono persino l’etichetta interna `Hook:`. Il generatore locale build_three_case_payloads.py prende le prime otto parole dei titoli del gruppo. Un titolo troncato può interrompere una frase o confondere l’identità di chi parla.

Nel preflight Villa v14 la sovrapposizione con un episodio precedente era del 44% su sequenze di otto parole. La versione locale del generatore attiva automaticamente allow_script_overlap per Villa. Distinguere le ripetizioni interne dalle revisioni autorizzate di uno stesso episodio.

## Dove intervenire

- [`preflight_script_overlap.go`](../../../internal/capabilities/script/preflight_script_overlap.go)
- [`preflight_clip_semantic.go`](../../../internal/capabilities/script/preflight_clip_semantic.go)
- [`scene_bindings.go`](../../../internal/capabilities/scripts/workunits/scene_bindings.go)
- [`generation_envelope.go`](../../../internal/kernel/script/generation_envelope.go)

Precedente su [identità dell’episodio e sovrapposizione](../postmortem-sessione-20261215/10-lineage-episodio-retry-overlap-e-audit.md).

## Soluzione passo per passo

1. Assegnare al raccordo l’ID del gruppo, i timecode e i riferimenti alle frasi pertinenti. Separare etichette interne, appunti e testo pronunciabile. Rimuovere indicazioni di regia e verificare che i riferimenti a persona e voce siano documentati.

2. Generare una frase completa che introduca ciò che le clip successive aggiungono. Per raccordi multipli usare l’elemento comune alle fonti. Se non emerge un nesso, dividere il gruppo o segnalare la necessità di revisione.

3. Applicare le soglie di parole del formato senza testo di riempimento. Verificare lingua, frasi interrotte, ripetizioni di incipit e chiusure e presenza di etichette. Segnalare gli ID coinvolti e rigenerare soltanto i raccordi difettosi.

4. Separare la verifica di ripetizione interna dal confronto con lo storico. Per una revisione collegare esplicitamente predecessore e motivazione. Rimuovere dal generatore ogni autorizzazione automatica basata sul nome del caso. Mantenere il controllo sui duplicati di altri progetti.

5. Rivedere l’epilogo contro le fonti del caso corrente. Controllare che non erediti conclusioni dal template, che distingua fatti e dichiarazioni e che non ripeta il corpo per raggiungere il minutaggio.

## Prove da aggiungere

- Usare i 104 testi come modello di una fixture sintetica. Il controllo deve riconoscere la frase comune anche se gli inizi sono tutti differenti.
- Provare un’etichetta di lavorazione, una citazione legittima, un nome ambiguo e un raccordo sotto il minimo. Verificare che i testi corretti rimangano immutati.
- Provare un rifacimento motivato dello stesso episodio e una copia identica su un altro episodio. La prima autorizzazione non si trasferisce.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/script -run 'Overlap|Semantic|Editorial' -count=1
go test ./internal/capabilities/scripts/{workunits,payloadcheck} ./internal/kernel/script -count=1
```

## Criteri di chiusura

- [ ] Ogni raccordo introduce il gruppo giusto e si può verificare sulle fonti.
- [ ] Nessuna etichetta interna passa al TTS e la chiusura ripetuta dei 104 testi è intercettata.
- [ ] Le eccezioni di sovrapposizione sono circoscritte, motivate e controllabili.
