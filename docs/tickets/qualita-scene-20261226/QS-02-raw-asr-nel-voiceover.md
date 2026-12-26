# QS-02 — ASR grezzo, troncato e duplicato dentro `source_text` e voiceover

**Stato:** CHIUSO — gate `RawASRFindings` e contratto SSOT implementati; misurati 0 `…`, 0 marcatori ASR e 0 topic ripetuti sui 11 payload rigenerati. Il gate QT-REG copriva connettivi e virgolette, non la qualità del trascritto: QS-02 chiude quel buco specifico.
**Priorità:** P0 (è la causa più udibile del «script generato al volo»; il TTS legge le troncature e le ripetizioni).
**Area:** `ops/scripts/longform_text_contract.py`, `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`, `ops/jobs/malanga_5ep_20261225/build_payloads.py`, `ops/jobs/garlasco_recent_5ep_20261225/payloads`, `internal/capabilities/scripts/usecase/gencore/{script_quality_gate.go,generation_validator.go,engine_prompt.go}`.

## Sintomo

Il voiceover contiene frammenti di Whisper incollati così come arrivano: incipit esitativi (`Eh`, `Allora`, `dunque`), maiuscole dopo due punti, frasi tagliate a metà, e — nei payload rigenerati — la stessa frase due volte di fila (prima come `topic`, poi come `source_text`).

## Evidenza

**Evidenza:** job del 25/12 e payload rigenerati; metodo e comandi in [VERIFICA.md](VERIFICA.md).

### Job consegnati

| Job | Scena | Testo reale |
|---|---|---|
| `garlasco_v8_ep02` | `c01` | «l'attenzione si concentra su Lo sono state ad opinione di tutte le parti e del giudicante, quindi credo che.» |
| `mafia_v8_ep03` | `c01` | «il focus si sposta su Dell'Ndrangheta, i fratelli nel senso ovviamente, lato. Nel merito: dell'Ndrangheta, i fratelli nel senso ovviamente, lato.» |
| `malanga_ep05` | `c24` | «si affronta: Eh, dunque, dal mio punto di vista io ho insegnato chimica organica…» |

Conteggi sui 14 job italiani: `:` + maiuscola 21–33 per episodio Mafia/Malanga; incipit ASR fino a 9 per episodio Malanga; virgolette aperte senza chiusura 7–18 per episodio Garlasco (18 in `garlasco_v8_ep05`).

### Payload rigenerati (dopo la wave QT-REG)

| Serie | Segmenti | Con `…` | Topic ripetuto dentro `source_text` | Esempio |
|---|---:|---:|---:|---|
| Mafia v8 | 240 | 180 (75%) | 177 (74%) | `mafia_v8_ep01-c02`: «Procuratore aggiunto di Catania, mio carissimo amico. procuratore aggiunto di Catania, mio carissimo amico. E che ne sa Alfonso…?» |
| Malanga | 230 | 127 (55%) | 162 (70%) | `malanga_ep01-c01`: «Delle istruzioni foniche della fettina che noi tagliavamo. delle istruzioni foniche della fettina che noi tagliavamo…» |

La causa è visibile nel codice: `clean_snippet()` (mafia r.211, malanga r.198) fa `s[:max_len].rsplit(" ",1)[0] + "..."`, e `build_commentary()` (mafia r.295–298, malanga r.337–341) costruisce `facts = topic + detail` dove `detail` ricade sul `transcript` quando `summary` è vuoto. Esempio concreto: `malanga/clip_pool.json` prima riga ha `summary: ""` e `transcript` pieno → il narration segment riprende letteralmente l'ASR.

## Causa radice

1. Il builder usa il **trascritto comeditto narrativo**, non come prova. Il contratto QT-REG ha introdotto `safe_quote()`, ma `beat_text()` riceve già `facts` sporchi di ASR e `normalize_topic()` tronca a 95 caratteri con `…` invece di scegliere una frase completa.
2. `normalize_topic()` (`longform_text_contract.py:74`) e `clean_snippet()` applicano due troncature indipendenti della stessa frase → duplicato quasi identico (cambia solo l'iniziale maiuscola).
3. Il gate Go controlla solo connettivi, incipit ripetuti e virgolette bilanciate (`AntiTemplateFindings`, `script_quality_gate.go:112`): non ha regole per `…`, ASR incipit o frase ripetuta tra `topic` e `source_text`.
4. `cleanSegmentSourceText()` (`engine_prompt.go:64`) rimuove le istruzioni redazionali legacy, ma non sa che un frammento ASR non è evolve evidence; il modello lo riceve come `Source text:` (`engine_prompt.go:308`) e lo espande.

## Soluzione completa

Vedi [SOLUZIONI-STRUTTURALI.md — §QS-02](SOLUZIONI-STRUTTURALI.md#qs-02--asr-grezzo-fuori-dalla-narrazione). Sintesi: `clean_asr_beat()` nel contratto Python (una frase completa, niente `…`, niente incipit, de-duplicazione topic/fatti), `safe_quote()` con sola citazione completa, nuovo gate `RawASRFindings` in Go e prompt che etichetta il trascritto come `AUDIO EVIDENCE (do not repeat verbatim)`.

## Acceptance

- Nei 10 payload rigenerati: `…` = 0 in `topic` e `source_text`, duplication `topic`↔`source_text` = 0, marcatori ASR (`Eh`, `Allora`, `Vabbè`, `dunque`, `ehm`) = 0, `:` + maiuscola = 0.
- `velox preflight --offline --json` rifiuta un payload con «Allora ascoltate bene perch adesso mand…» e con «…» in `source_text`, con messaggi `RAW_ASR_MARKER`, `RAW_ASR_TRUNCATION`, `RAW_ASR_DUPLICATE`.
- `go test ./internal/capabilities/scripts/usecase/gencore/... ./internal/capabilities/scripts/payloadcheck/... -count=1` e `pytest ops/tools/tests/test_build_longform_story_payload.py -q` verdi.
- I dati dei 15 job storici non vengono alterati: sono la baseline del difetto.
