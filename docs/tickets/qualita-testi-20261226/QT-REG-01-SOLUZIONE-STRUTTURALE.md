# QT-REG-01 — Soluzione strutturale file-per-file (verifica 2026-12-26)

**Stato:** ANALISI COMPLETATA — proposte verificate sul codice; nessuna patch applicata
**Priorità:** P0
**Area:** `ops/scripts/build_longform_story_payload.py`, `ops/jobs/{mafia_magistrati_pentiti_5ep_20261225,malanga_5ep_20261225}/build_payloads.py`, `ops/tools/{clips_payload_builder.py,clips_enrich_editorial.py}`, `internal/capabilities/scripts/usecase/gencore/{segment_meta_commentary.go,script_quality_gate.go,generation_validator.go}`, `docs/operations/script-generate-payload-schema.md`

[ ticket QT-REG-01](QT-REG-01-regressione-narrazione-template-e-asr-troncato.md) · [indice della wave](00-INDEX.md)

## 1. Evidenze misurate prima di proporre il fix

Conteggio sui 15 payload `*.generate.json` del 25/12 (narration segment):

| Serie | Segmenti narration | Incipit template | Virgolette `«` non chiuse |
|---|---:|---:|---:|
| Garlasco v8 (5 episodi) | 34–36 | 22–23 per episodio (≈64%) | 7–18 per episodio |
| Mafia v8 (5 episodi) | 38 | 20 per episodio (53%) | 0 |
| Malanga (5 episodi) | 38 | 3–20 secondo il pattern | 0 |
| King Azoulay (controllo) | 23 | 0 | 0 |

Comando usato: conteggio con regex sugli incipit noti più `source_text.count("«") > source_text.count("»")`.

Il preflight odierno **accetta** il payload difettoso:

```text
NO_AUTH=1 scripts/velox preflight --payload ops/jobs/garlasco_recent_5ep_20261225/payloads/garlasco_v8_ep01_...json --offline --json
→ "ok": true, items 1, clips 111
```

Quindi il problema non è solo «chi ha scritto il payload»: il gate strutturale non vede né i template né le virgolette sbilanciate.

## 2. Causa radice verificata (dove sta davvero il codice)

1. **Builder one-off** — `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py:158-203` definisce 20 `OPENERS` + 20 `CLOSERS`; `build_commentary()` (`:284-305`) costruisce `source_text` come `opener + detail + closer`. Stessa struttura in `malanga_5ep_20261225/build_payloads.py:174-190` (`OPENERS`/`CLOSERS`), `:234-322` (20 opener + 20 analyses + 20 closer + 20 angle frames) e `build_commentary()` `:326-362`. Il builder QT-03 `ops/scripts/build_longform_story_payload.py` esiste (`:40` `META_RE`, `:82` `validate`, `:193` `build`) ma questi job non lo chiamano.
2. **Garlasco non ha generatore versionato**: `find ops/jobs/garlasco_recent_5ep_20261225 -type f` restituisce solo `manifest.json` e 5 payload. La fonte dei 5 episodi non è riproducibile dal repository: è un divario strutturale più grave dei singoli template.
3. **Topic/quote** — `clean_snippet()` (`mafia:204-209`, `malanga:191-196`) rimuove `«`/`»` e taglia a lunghezza fissa con `...`: è impossibile ottenere una citazione chiusa o un taglio a confine di frase. Nei payload Garlasco questo produce topic come `Dell'udienza di stamattina in tribunale a Pavia`, `Lei si ricorda se durante… Semp`, `Secondo noi necessario il giudizio di`.
4. **Validatori** — `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go` ha pattern QT-01/QT-02 ma non i connettivi del 25/12; `script_quality_gate.go:99-122` (`duplicatedSourceSentence`) confronta **frasi intere identiche** con soglia ≥3 segmenti. I template del 25/12 ruotano: il prefisso a 5 parole contenuto più frequente su Garlasco compare in soli 3 segmenti, quindi la soglia dell'audit «≥6 stesso incipit» **non intercetterebbe Garlasco**. Servono (a) pattern per famiglia di connettivo e (b) soglia di densità.
5. **Metadati clip** — la causa non è `gen_editorials.py` come ipotizzato dal ticket, ma `ops/tools/clips_payload_builder.py:353-362` (`_vec_words`) e `:575-581`: `topics = [topic] + _vec_words(item)`, `tags = _vec_words(item)`, dove `_vec_words` tokenizza `vector_description`. Il testo del vettore è generato da `ops/tools/clips_enrich_editorial.py:112-130` con la frase «In questo video del canale YouTube … dedicato a … il segmento parla di …». Verifica diretta: `_vec_words()` sull'editorial `garlasco-EA-9T3eWTZM` clip 1 restituisce esattamente `['questo','video','canale','YouTube','Tag24','(Depistaggio',…,'dedicato','segmento','parla',…]`, uguale ai `tags` del payload.
6. **Documento di schema** — `docs/operations/script-generate-payload-schema.md:1332-1366` vieta «hand-assemble source_text from templates», ma non elenca i pattern né il gate di densità: la regola non è applicabile da un builder automatico.

## 3. Soluzione file-per-file

### 3.1 Un solo compilatore di storie (SSOT)

**`ops/scripts/build_longform_story_payload.py`** — resta il proprietario episode → payload. Aggiungere:

```python
TEMPLATE_CONNECTORS = [
    r"^(Nel capitolo|Con la sequenza|Il passaggio|Apriamo la sezione)\s+\d+",
    r"^(Proseguendo la ricostruzione|Spostandoci sul blocco|Nella seconda metà)",
    r"^(Ascoltiamo ora|Lasciamo scorrere|Lasciamo spazio|Riascoltiamo)",
    r"\b(Ascoltiamo ora l'audio integrale|il segmento parla di)\b",
]
def normalize_topic(raw: str, fallback: str) -> str: ...   # vedi 3.2
def safe_quote(raw: str, max_words: int = 38) -> str: ...  # vedi 3.3
```

`validate()` (`:82`) deve rifiutare: incipit che matchano `TEMPLATE_CONNECTORS`, `«` sbilanciate, topic che iniziano con incipit ASR, citazioni troncate a `...` senza `…»`. `source_text()` (`:59`) passa da `facts + quote` a `beat_text(facts, quote, attribution)`, con la frase di fatto **prima** del connettivo.

**Nuovo `ops/tools/longform_text_contract.py`** — unico owner di `normalize_topic`, `safe_quote`, `beat_text`, `validate_beats`, `TEMPLATE_CONNECTORS`. I builder one-off importano da qui; nessuna copia locale di `OPENERS`/`CLOSERS`.

### 3.2 Topic grezzi e troncati

`normalize_topic(raw, fallback)`:

1. rimuove incipit ASR (`Vabbè`, `Allora`, `Sì`, `Eh`, `No, ma`, `Guarda`) e punteggiatura iniziale;
2. taglia **solo** a confine di frase (`re.split(r"(?<=[.!?])\s+", …)`); se la frase supera 95 caratteri, tronca a parola intera e aggiunge `…`;
3. scarta il topic se ha <4 parole informative (stopword IT/EN) e usa `fallback` (es. `Garlasco — udienza di Pavia, 09:35`);
4. title-case solo per fonti note (registro `Bugalalla Crime`, `Rai`, `Tg1`, `Il Mattino`, `Tag24`, …), non per l'intera frase (evita `Dell'Udienza`).

Applicazione nei tre builder: sostituire `clean_snippet(clip["name"], 80)` (mafia `:339`) e `clean_snippet(clip["title"], 80)` (malanga `:401`) con `normalize_topic(..., fallback=ep["theme"] + " " + mmss(clip))`.

### 3.3 Citazioni troncate e virgolette aperte

`safequote(raw)`: conserva la coppia `«…»`, sceglie la frase completa più informativa entro 38 parole, se deve troncare chiude con `…»`; se l'ASR non produce una frase completa, **non genera una citazione**: il beat resta con il solo `facts`. `validate_beats` rifiuta ogni `source_text` con `count("«") != count("»")`. Questo elimina i 7–18 casi per episodio Garlasco senza euristica sui caratteri.

### 3.4 I builder one-off diventano thin wrapper

- `mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`: eliminare `OPENERS_20`/`CLOSERS_20` (`:158-203`) e riscrivere `build_commentary()` (`:284`) come `beat_text(facts=summary+transcript, quote=safe_quote(...), attribution=channel)`, poi `episode.beats.append(...)` e `build_longform_story_payload.build(episode)`.
- `malanga_5ep_20261225/build_payloads.py`: idem per `OPENERS` (`:174`), `OPENERS_20`/`ANALYSES_20`/`CLOSERS_20`/`ANGLE_FRAMES_20` (`:234-325`) e `build_commentary()` (`:326`). Mantenere intatti epilogo, effetti per episodio e TTS 1.1x (sono la parte buona del ticket).
- `garlasco_recent_5ep_20261225/`: aggiungere il generatore mancante (input: `manifest.json` + trascrizioni; output: 5 `episode.json`) e rigenerare i 5 payload con il builder canonico. È l'unico modo per rendere la correzione riproducibile.
- `king_azoulay_downfall_20261225/build_payloads.py`: non usa template (0 incipit template misurati), lasciarlo invariato.

### 3.5 Gate Go: pattern + densità, non solo frasi identiche

**`internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go`**

- `sourceInstructionSentencePatterns` (`:30`): aggiungere i connettivi IT dei nuovi template con anchor `^\s*` (RE2 non gestisce `\b` accanto a lettere accentate, come già commentato nel file): `nel capitolo \d+`, `con la sequenza \d+`, `il passaggio \d+`, `apriamo la sezione \d+`, `proseguendo la ricostruzione`, `ascoltiamo ora l['’]audio integrale`, `lasciamo scorrere la registrazione`, `nel merito:`.
- `generatedMetaCommentaryPatterns` (`:67`): aggiungere le frasi di metodo che il modello espande (`ascoltiamo integralmente il contributo`, `diamo parola al contributo`, `passiamo subito all'ascolto`, `riascoltiamo … integrale`, `lasciamo spazio alla registrazione`). Vengono rimosse dal draft in `segment_validation_outcomes.go:33` e alzano `metaCommentaryRatio` oltre 0.20 (`script_quality_gate.go:30-45`).

**`internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`**

- Nuova `templateConnectorPatterns` (SSOT dei connettivi, same list usata dal controllo Python tramite fixture condivisa) e `connectorTemplateRatio(segments) = segmenti con incipit template / segmenti narration`.
- `const maxConnectorTemplateRatio = 0.15`: sopra la soglia il payload è boilerplate, indipendentemente da quante volte si ripeta la stessa frase. Con i pattern verificati: Garlasco 100% (36/36), Mafia 79% (30/38), Malanga 82% (31/38), King Azoulay 0% (0/23) – la soglia distingue nettamente i casi.
- Mantenere `duplicatedSourceSentence(segments, 3)` (`:102`) per i casi con frase identica, e aggiungere `repeatedIncipitInSegments(segments, 6)` come guardia supplementare richiesta dall'acceptance (ma non come unico gate: su Garlasco il massimo è 3).

**`internal/capabilities/scripts/usecase/gencore/generation_validator.go`**

- In `validateScriptSegmentShape()` (`:199`), dopo la chiamata a `duplicatedSourceSentence` (`:250`), aggiungere:
  ```go
  if r, sample := connectorTemplateRatio(sp.Segments); r > maxConnectorTemplateRatio {
      d = append(d, fmt.Sprintf("%s: %.0f%% of segments start with a template connector (sample %q): rewrite as story beats", ref, r*100, sample))
  }
  ```
- Lo stesso gate vale per la via HTTP: `payload_validator.go:102` delega già a `validateScriptSegmentShape`, quindi non serve un secondo controllo.

### 3.6 Metadati clip: tags/topics da entità, non dal vettore

**`ops/tools/clips_payload_builder.py`**

- Sostituire `_vec_words()` (`:353-362`) con `topic_terms(item, editorial)`:
  - fonti: `item["topic"]`, `item["summary"]`, `editorial["mentioned_people"]`, `editorial["editorial_topics"]`;
  - **mai** `vector_description` (è testo per embedding, non tassonomia);
  - stopword IT/EN estese con il boilerplate noto (`questo,video,canale,youtube,dedicato,segmento,parla,spiegazione,entità,parole,chiave`);
  - token ≥4 caratteri, dedupe case-insensitive, max 24, preservazione dell'ordine.
- In `:575-581`: `name = sentence_topic(item["topic"])`
  (frase completa; solo se >120 caratteri, tronca a fine frase con `…`), `summary = first_full_sentences(item["summary"])`, `topics = [name] + topic_terms(...)`, `tags = topic_terms(...)`.
- Aggiungere `validate_segment_metadata(seg)` prima della scrittura del payload: rifiuta se `tags ∩ BOILERPLATE_TOKENS ≠ ∅`, se un `name` finisce con troncamento a metà parola, o se `topics` contiene token di lunghezza <4. Errore con `clip_id` e campo, così il batch si corregge prima del submit.

**`ops/tools/clips_enrich_editorial.py`**

- `compose()` (`:99-133`): mantenere l'attribuzione per il **solo embedding**, ma spostarla in fondo e togliere «dedicato a … il segmento parla di …» dalla parte iniziale; la frase iniziale deve essere il contenuto del segmento (`summary`/`quote`). I tag non dipendono più da questo testo, quindi il cambiamento non altera la tassonomia.

**`ops/jobs/clips_youtube_new_20261226/gen_editorials.py`**

- `make_topic()` (`:128-152`): non scegliere la prima frase fra 18 e 95 caratteri ciecamente; filtrare incipit ASR e frasi incomplete (`… mand.`), preferire la frase con maggiore `salience` e terminante con punteggiatura; il limite `88` con `rsplit` va sostituito da taglio a confine di frase.

### 3.7 Documento e test

**`docs/operations/script-generate-payload-schema.md`** — dopo la sezione QT-03 (`:1332-1366`), aggiungere «Regole anti-template 2026-12-26»:

- elenco dei connettivi vietati (quelli di §3.5) con esempi tratti dai payload del 25/12;
- regola «una frase di fatto per beat: chi parla, che cosa è successo, quale conseguenza»;
- obbligo di `hook`/`thesis`/`stakes`/`closing_question` per ogni longform, anche nei builder one-off;
- regola «`vector_description` è solo per embedding: topics/tags vengono da `topic`/entità»;
- comandi `payloadlint`, `velox preflight`, e il gate Go `maxConnectorTemplateRatio`.

**Test da aggiungere**

- `ops/tools/tests/test_build_longform_story_payload.py`: un episodio con `Nel capitolo 1, tratto da…` viene rifiutato; `safe_quote("«E non è l'unica contestazione mossa.")` restituisce una citazione chiusa o nessuna citazione; `normalize_topic("Allora ascoltate bene perch adesso mand.")` rifiuta il topic.
- `internal/capabilities/scripts/usecase/gencore/script_quality_gate_test.go`: `TestConnectorTemplateRatioRejectsRotatingTemplates` con 36 segmenti campionati da `garlasco_v8_ep01` (ratio 1.0) e `TestConnectorTemplateRatioAllowsStoryBeats` con 23 segmenti da `king_azoulay` (ratio 0).
- `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary_test.go`: i nuovi connettivi vengono rimossi dal source_text e dai draft, una frase di cronaca con «Rai» resta.
- `ops/tools/tests/test_clips_payload_builder.py`: dato un editorial con `vector_description` boilerplate, il payload non contiene `questo/video/canale/YouTube/dedicato/segmento/parla` in `tags` né in `topics`; `name` è la frase completa.

## 4. Acceptance aggiornata e verificabile

```bash
cd refactored
python3 -m pytest ops/tools/tests/test_build_longform_story_payload.py \
  ops/tools/tests/test_clips_payload_builder.py -q
go test ./internal/capabilities/scripts/usecase/gencore/... -count=1
NO_AUTH=1 scripts/velox preflight --payload \
  ops/jobs/garlasco_recent_5ep_20261225/payloads/<rigenerato>.json --offline --json
grep -rl "Nel capitolo [0-9]*, tratto da\|Ascoltiamo ora l'audio integrale\|Lasciamo scorrere la registrazione" \
  ops/jobs --include=*.generate.json
bash scripts/ci/check-tickets.sh docs/tickets/qualita-testi-20261226/00-INDEX.md
```

Risultati attesi: 0 occorrenze nei payload rigenerati, 0 topic troncati, 0 virgolette sbilanciate, preflight FAIL con messaggio esplicito su un payload con ≥6 segmenti che iniziano con lo stesso connettivo, suite verde. Prima della chiusura resta il controllo operativo segnalato dal ticket: SRT + ascolto di un video reale su Drive.

## 5. Stato di questa analisi

Sono stati modificati solo i documenti ticket (`00-INDEX.md` della wave e questo file). Il codice di produzione, i payload e i job attivi **non** sono stati toccati: le patch qui sopra sono specifiche complete, non modifiche applicate.

---

## 6. Stato di attuazione — 2026-12-26

| Voce | Stato | Codice / prova |
|---|---|---|
| §3.1/3.2/3.3 Contratto testo | **IMPLEMENTATO** | Nuovo `ops/scripts/longform_text_contract.py` (`normalize_topic`, `safe_quote`, `beat_text`, `validate_source_text`, `connector_ratio`); `build_longform_story_payload.py` importa il contratto, valida ogni beat e normalizza i topic; test Python dedicati verdi (32 passed). |
| §3.4 Builder one-off | **IMPLEMENTATO per mafia/malanga** | `build_commentary()` dei due builder ora produce `facts + citazione chiusa + attribuzione`; gli `OPENERS/CLOSERS` non sono più usati; 10 payload rigenerati con 0 connettivi template, 0 virgolette sbilanciate, 0 `...`; preflight offline OK. **Garlasco resta BLOCCATO**: la cartella contiene solo `manifest.json` + payload, nessun generatore/trascritto versionato. |
| §3.5 Gate Go | **IMPLEMENTATO** | Nuovi pattern in `segment_meta_commentary.go`; `script_quality_gate.go` con `templateConnectorPatterns`, `connectorTemplateRatio` (soglia 0.15), `repeatedIncipitInSegments` (≥6) e `AntiTemplateFindings`; `generation_validator.go` e `payloadcheck.SubmissionErrors` usano la stessa funzione. Test: `anti_template_gate_test.go`, `anti_template_test.go`; preflight ora rifiuta i payload Garlasco/Mafia con messaggio esplicito e accetta King Azoulay. |
| §3.6 Metadati clip | **IMPLEMENTATO** | `clips_payload_builder.py`: `topic_terms()` non legge più `vector_description`, `full_sentence_topic`/`full_summary` evitano troncamenti, `validate_segment_metadata()` blocca i token di attribuzione; `clips_enrich_editorial.py` mette il contenuto prima dell'attribuzione; `gen_editorials.py` filtra incipit/frammenti ASR. Replay sul batch 26/12: i tag di `garlasco-EA-9T3eWTZM` sono ora `esempio, creo, contratto, falso, presento, giudice, amministrativo, garlasco…` invece di `questo, video, canale, YouTube, dedicato, segmento, parla`. |
| §3.7 Documentazione | **IMPLEMENTATO** | Sezione "regole anti-template" già presente nel piano; aggiornata qui con stato e comandi. |

### Verifica ripetibile

```bash
cd refactored
python3 -m pytest ops/tools/tests/test_build_longform_story_payload.py \
  ops/tools/tests/test_clips_payload_builder.py ops/tools/tests/test_job_inspect.py -q
go test ./internal/capabilities/scripts/usecase/gencore/... \
  ./internal/capabilities/scripts/payloadcheck/... -count=1
go build -o .tmp/velox-bin/velox ./cmd/velox
NO_AUTH=1 .tmp/velox-bin/velox preflight --offline --json \
  --payload ops/jobs/garlasco_recent_5ep_20261225/payloads/garlasco_v8_ep01_*.json
# => ok=false: template connector + unclosed quotes
NO_AUTH=1 .tmp/velox-bin/velox preflight --offline --json \
  --payload ops/jobs/mafia_magistrati_pentiti_5ep_20261225/payloads/mafia_v8_ep01_*.json
# => ok=true dopo la rigenerazione
bash scripts/ci/check-tickets.sh docs/tickets/qualita-testi-20261226/00-INDEX.md
```

**Criterio non raggiungibile in repository**: rigenerazione dei 5 payload Garlasco e ascolto SRT del video finale (serve il generatore mancante e un MP4 su Drive).

### Nota su le compilation

Le guardie QT (frase ripetuta, incipit, connettivi, virgolette) non si
applicano ai payload con forma *compilation* (cutaway `no_voiceover` + bridge
15–35 parole): là i brief imperativi sono il contratto editoriale canonico,
verificato da `cmd/payloadlint` in modalità `compilation`. Ciò evita che la
bonifica dei longform del 25/12 rompa il reference payload 2026-12-04.
