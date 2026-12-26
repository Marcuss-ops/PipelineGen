# QT-REG-01 — Regressione: narrazione di nuovo template-driven, quote e topic ASR troncati

**Stato:** APERTO — regressione dei ticket [QT-01](../qualita-testi-20261224/QT-01-boilerplate-source-text.md), [QT-02](../qualita-testi-20261224/QT-02-meta-commentary-narrazione.md), [QT-03](../qualita-testi-20261224/QT-03-struttura-narrativa-payload.md) e [QT-05](../qualita-testi-20261224/QT-05-budget-parole-e-epilogo.md), chiusi il 2026-12-24.
**Priorità:** P0 (difetto visibile nel voiceover distribuito; impatto su tutti i longform del 25/12)
**Area:** `ops/jobs/garlasco_recent_5ep_20261225/payloads`, `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/payloads`, `ops/jobs/malanga_5ep_20261225/payloads`, `ops/jobs/clips_youtube_new_20261226/{editorial,payloads}`, builder `ops/scripts/build_longform_story_payload.py`, validatore `internal/capabilities/scripts/usecase/gencore`.

## Sintomo

Le **conclusioni** (epilogo) sono migliorate in modo evidente, ma il **corpo** dei video prodotti il 25/12 è tornato a essere un collage di frasi fatte attorno a citazioni troncate prese dall'ASR. Esempio reale, `garlasco_recent_5ep_20261225/payloads/garlasco_v8_ep01_revisione_stasi_brescia_20261225.generate.json`, 36 segmenti `narration` + 10 `epilogue`, 2047 parole, ~39,8 min:

> `garlasco_ep01-c01`: «Nel capitolo 1, tratto da Bugalalla Crime, l'attenzione si concentra su **Dell'udienza** di stamattina in tribunale a Pavia. Dalle parole originali traspare il passaggio chiave: «Ad avanzare la richiesta era stata l'avvocato Valeria Francesca Mettica, legale di Maria Rosa Poggi, zia». Ascoltiamo ora l'audio integrale del capitolo 1 (40 secondi) per distinguere fatti accertati e tesi aperte.»

> `garlasco_ep01-c02`: «…Il cuore dell'estratto sta in questa formulazione: **«E non è l'unica contestazione mossa.**» (virgoletta di apertura senza chiusura)

> `garlasco_ep01-c20`: «…dedicato a **Allora ascoltate bene perch adesso mand.**»

## Evidenza

| Difetto | Prova concreta | File |
|---|---|---|
| Template cycled | 8–9 formule fisse ("Nel capitolo N, tratto da…", "Con la sequenza N di…", "Il passaggio N, documentato da…", "Apriamo la sezione N con un contributo di…", "Proseguendo la ricostruzione, la tappa N…") ripetute per 36 scene; la formula "Ascoltiamo ora l'audio integrale…" / "Lasciamo scorrere la registrazione N…" occupa 8–12 parole di puro metodo per scena. | `garlasco_recent_5ep_20261225/payloads/garlasco_v8_ep01_*.json` |
| Topic ASR grezzo e troncato | «Vabbè, se ho avuto questo dato nel 2007», «Allora ascoltate bene perch adesso mand.», «GTA Mattia» (anche "Mario Lorenzini - Interviste", "FABRIZIO CORONA" come fonte), «Chiesto alla cassazione nel 2013 che ven.» | `garlasco_v8_ep01`, `garlasco_v8_ep05`, `malanga_ep01_coscienza_tempo_20261225` |
| Citazioni troncate / virgolette aperte | «E non è l'unica contestazione mossa. (senza `»`); «No, no, è una cosa personale». | `garlasco_v8_ep01`, `garlasco_v8_ep05` |
| Grammatica rotta dal template | "l'attenzione si concentra su **Dell'**udienza…"; "entriamo direttamente nel nodo legato a **Lei si ricorda se…**" | `garlasco_v8_ep01` |
| Stesso pattern su serie diverse | «Nel capitolo 1, ripreso da La7 Attualità, il focus si sposta su…»; «Nel passaggio numero 1, raccolto da Mario Lorenzini…» | `mafia_v8_ep04_de_gennaro_pentiti_contorno_20261225`, `malanga_ep01` |
| Metadata clip inquinati | `topics`/`tags` contengono la frase introduttiva del generatore e parole generiche ("questo", "video", "canale", "YouTube", "(Depistaggio", "frode", "dedicato", "segmento", "parla"); `name` e `summary` troncati a metà parola ("Garlasco clip procura di brescia e indag.", "che sta raccon."). | `clips_youtube_new_20261226/payloads/garlasco-EA-9T3eWTZM.json`, `.../editorial/orlandi-O6rHXBfjoZE.json` |
| Parte buona, da non rompere | Epilogo 10 blocchi originali, con date/atti/corti e distinzione tra fatti e ipotesi; effetti per episodio (vignette, sharpen, chromatic_aberration, bloom…), TTS 1.1x, epilogo parlato senza clip in coda. | `garlasco_recent_5ep_20261225/manifest.json`, epiloghi `garlasco_v8_ep01` |

Il pattern è **lo stesso** descritto in QT-01/QT-03 come risolto il 24/12: il motore riceve `source_text` già pronunciabile in forma di formula e lo espande, invece di ricevere un beat di storia. La wave QT aveva chiuso su payload `ops/jobs/*longform*`; i batch del 25/12 usano naming e builder diversi (`garlasco_v8_*`, `mafia_v8_*`, `malanga_*`), quindi **sfuggono alla Bonifica QT**.

## Causa radice (ipotesi verificabile)

1. I builder one-off delle nuove serie (`mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`, equivalenti per garlasco/malanga non committati) costruiscono `source_text` con template di connessione + `topic` estratto da trascrizione, senza passare dal builder narrativo QT-03 (`ops/scripts/build_longform_story_payload.py`).
2. Il `topic` non è normalizzato: nessun troncamento a confine di parola/frase, nessuna rimozione di incipit ASR ("Vabbè", "Allora", "Sì"), nessuna capitalizzazione delle fonti.
3. Le citazioni vengono tagliate a lunghezza fissa senza chiudere le virgolette; il TTS legge e i sottotitoli mostrano il troncamento.
4. I validatori QT-01/QT-02 filtrano i pattern del vecchio boilerplate ("In questa parte è utile fermarsi", "verificare quale fonte sostiene") ma non i nuovi template ("Nel capitolo N, tratto da…", "Ascoltiamo ora l'audio integrale…").
5. Il builder clip genera `topics/tags` dalla riga di presentazione del video + dal `vector_description`, non dalle entità del segmento.

## Fix richiesto (file per file da confermare)

- `ops/scripts/build_longform_story_payload.py`: usare il builder QT-03 per **tutti** i longform nuovi; vietare i connettivi catalogati qui in `source_text`; richiedere `hook`/`tesi`/`posta` espliciti.
- `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go`: estendere i pattern meta ai connettivi "_Nel capitolo N, tratto da_ / _Con la sequenza N di_ / _Ascoltiamo ora l'audio integrale_ / _Lasciamo scorrere la registrazione_"; marcare come meta anche le frasi che parlano del mezzo invece che del fatto.
- `internal/capabilities/scripts/usecase/gencore/generation_validator.go`: estendere `duplicatedSourceSentence` con soglia su prefissi/frammenti ricorrenti (non solo righe identiche): >=6 scene con lo stesso incipit → rifiuto.
- Builder topic/quote: troncare solo a fine frase o aggiungere `…` + chiusura `»`; rimuovere incipit ASR; title-case delle fonti; scartare topic < 4 parole utili.
- Builder clip (`clips_youtube_new_20261226/gen_editorials.py` e equivalente payload builder): `topics/tags` da entità+riproduzione del segmento, non dalla boilerplate del generatore; stopword IT/EN; `name` = frase completa.
- `docs/operations/script-generate-payload-schema.md`: sezione "regole Anti-template" con i pattern vietati, aggiornata al 26/12.

## Acceptance

- Su `garlasco_v8_ep01` rigenerato: 0 occorrenze dei 9 connettivi, 0 topic troncati a metà parola, 0 virgolette non chiuse, almeno 1 domanda diretta e ≥3 citazioni complete entro i primi 5 segmenti.
- `grep -rl "Nel capitolo [0-9]*, tratto da\|Ascoltiamo ora l'audio integrale\|Lasciamo scorrere la registrazione" ops/jobs --include=*.generate.json` → 0 file (dopo rigenerazione/purge dei payload del 25/12).
- Un payload con lo stesso incipit in ≥6 segmenti viene rifiutato dal preflight con errore esplicito.
- `go test ./internal/capabilities/scripts/usecase/gencore/... -count=1` verde e `bash scripts/ci/check-tickets.sh docs/tickets/qualita-testi-20261226/00-INDEX.md` verde.
- Epilogo e differenziazione effetti/TTS restano invariati: la correzione non deve peggiorare la parte buona.

## Nota operativa

I file mp4 finali sono su Drive, non nel working tree: la diagnosi è stata fatta sui payload generati, non guardando il render. Prima della chiusura serve un controllo su un video reale (SRT + ascolto) per confermare che il voiceover legga davvero i template e le citazioni troncate.
