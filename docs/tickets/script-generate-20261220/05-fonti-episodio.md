# SG-05 — Impedire la selezione di clip estranee all’episodio

**Stato:** APERTO

**Priorità:** P0

**Area:** Selezione editoriale

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Sessione, righe 8401–16130, 32827 e 34778

## Problema e riproduzione

I tre Boosie originali dichiaravano 85 clip ciascuno. La revisione ha trovato interviste su persone e storie estranee. Nel generatore del batch generale, score_clip ordina per parole chiave e durata. Un candidato con zero corrispondenze resta eleggibile e la rotazione può spostarlo in testa. La soglia dei minuti amplifica l’errore. Il controllo semantico esistente tratta diversi esiti come avvisi.

## Dove intervenire

- [`build_all_remaining.py`](../../../ops/jobs/batch_20261219/build_all_remaining.py)
- [`build_boosie_fredo3.py`](../../../ops/jobs/boosie_fredo_rapdaily_20261219/build_boosie_fredo3.py)
- [`preflight_clip_semantic.go`](../../../internal/capabilities/script/preflight_clip_semantic.go)
- [`clip_requirements.go`](../../../internal/kernel/script/clip_requirements.go)
- [`media-clip-discovery-and-review.md`](../../../docs/operations/media-clip-discovery-and-review.md)

Il controllo dello stock è specificato in [SG-06](06-stock.md).

## Soluzione passo per passo

1. Definire per ogni episodio un elenco versionato di fonti ammesse, con ID del video sorgente, cartelle esistenti, intervalli pertinenti, soggetto e motivazione. Tenere distinti argomento della serie e contenuto del singolo episodio.

2. Per recuperare i candidati seguire la guida media, con ricerca ANN breve e filtri YouTube/video. Risolvere gli ID nel catalogo e applicare prima il filtro di provenienza. Escludere materiale QA, fonti vietate, copie dello stesso intervallo e file non collegabili alla fonte.

3. Confrontare titolo e tema con il testo del tratto selezionato. Usare il controllo semantico già esistente per segnalare conflitti e casi non misurati. Richiedere una verifica esplicita del tratto dubbio nel profilo rigoroso. Un nome nella descrizione dell’intervista non basta per ammetterne tutti i tagli.

4. Ordinare e ruotare soltanto gli estratti ammessi. Contare i minuti utilizzabili dopo i tagli e scartare sovrapposizioni accidentali. Se il minimo è irraggiungibile produrre un rapporto con minuti validi, deficit e motivi degli scarti.

5. Applicare la verifica anche ai riferimenti effettivi nel corpo, nelle intro, nei post_segments e nello stock selezionato. Rieseguirla al submit per intercettare modifiche successive al generatore.

## Prove da aggiungere

- Inserire nello stesso insieme un estratto corretto di 8 s, uno estraneo di 90 s e due finestre diverse della stessa intervista. Solo le finestre ammesse possono entrare nel video.
- Provare un contenitore misto Fredo Bang/Fredo Santana, fonte QA e asset senza trascrizione. Un escluso resta escluso anche cambiando episodio o ordine.
- Verificare che la durata insufficiente blocchi la preparazione senza recuperare clip generiche.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/script ./internal/kernel/script -count=1
```

## Criteri di chiusura

- [ ] Ogni utilizzo è riconducibile all’episodio e a una fonte ammessa.
- [ ] Una selezione insufficiente produce un deficit misurato e zero invii.
- [ ] Il risultato è ripetibile a parità di input e versione del catalogo.
