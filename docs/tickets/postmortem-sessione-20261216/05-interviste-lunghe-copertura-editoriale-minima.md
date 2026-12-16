# Ticket 05 — Interviste lunghe: nessuna soglia minima di copertura editoriale

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** selezione editoriale clip, gate pre-submit, qualità del batch
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

L'intervista NoJumper a Yaya Mayweather (`eaAHXmTPJEA`, circa 88 minuti) nel primo job `job_1797407565357251877_d67c5b38` ha prodotto solo **10 segmenti** (6 clip principali, 2 hook, 2 micro). L'utente ha reagito:

```text
per yaya trovami più clip che comunque ha fatto un'intervista da un ora e passa mi aspetto tante clip
```

È stato necessario un secondo passaggio editoriale con **48 segmenti** aggiuntivi (34 clip, 7 hook, 7 micro), portando il totale a 40 clip + 9 hook + 9 micro = 58 file.

Evidenze:

- `ops/jobs/clips_20261216/README.md`: Yaya primo job 10 segmenti, extra 48; totale 58.
- `ops/jobs/clips_20261216/editorial/yaya-eaAHXmTPJEA-more.json`: 34 clip con timestamp distribuiti su tutta l'intervista.
- Nessuno script o gate segnalava che 10 segmenti su 88 minuti erano una copertura insufficiente.

---

## 2. Causa radice

1. **Nessuna regola di copertura**: il builder controlla solo durata massima di ogni segmento (40 s clip, 15 s hook/micro) e numero minimo di battute, non il numero minimo di clip né la distribuzione temporale rispetto alla durata del video.
2. **Selezione manuale senza checklist**: la lettura del digest può fermarsi ai primi blocchi/snodi evidenti e trascurare sezioni successive; non c'è un audit automatico che dica “video 88 min, 6 clip principali, copertura 7% → insufficiente”.
3. **Nessun controllo di diversità**: nessun obbligo di coprire argomenti/fasce temporali diverse né di evitare che tutte le clip siano concentrate in pochi minuti.
4. **Nessun riscontro con l'utente prima del submit**: il batch viene inviato subito, poi l'utente scopre la scarsità e chiede un secondo job.

---

## 3. Serve un cambiamento strutturale?

**SÌ.** Serve un gate di copertura editoriale nel builder/tool unico (ticket 01), con soglie per durata e verifica di distribuzione, più una checklist operativa. Il gate non deve decidere quali clip scegliere, ma **bloccare o far confermare esplicitamente** selezioni palesemente povere.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Definire soglie oggettive

Proposta da validare con l'utente e poi fissare nel codice/documentazione:

| Durata sorgente | Clip principali minime | Hook min | Micro min | Copertura temporale |
| --- | --- | --- | --- | --- |
| ≤ 15 min | 4 | 1 | 1 | qualsiasi |
| 15–45 min | 8 | 2 | 2 | almeno 3 fasce da 10 min |
| 45–90 min | 20 | 4 | 4 | almeno 4 fasce da 15 min, gap massimo tra clip consecutive ≤ 20 min |
| > 90 min | 30 | 5 | 5 | almeno 5 fasce da 20 min, gap massimo ≤ 25 min |

Regole aggiuntive:

- ogni clip principale deve essere distinta per topic normalizzato (no duplicati semantici evidenti);
- almeno una clip per ogni macro-argomento del digest (es. infanzia, Floyd, relazioni, figli, carriera, faide);
- se il gate non viene raggiunto, la build si ferma con `COVERAGE_INSUFFICIENT` e stampa un report dei buchi temporali; override solo con `--allow-low-coverage` motivato.

### Fase B — Implementare `audit_coverage.py` nel tool canonico

1. Posizione: dentro `ops/tools/clips_payload_builder.py` come subcomando `audit`, o script separato `ops/tools/clips_audit_coverage.py`.
2. Input: job dir, `sources.json` (durata video), editoriale JSON (start/end di clip, hook, micro) e trascritto (per fasce temporali e copy).
3. Calcoli:
   - `duration_s` dal trascritto (`cues[-1].end_ms/1000`) o da `sources.json`/API info;
   - `n_clips`, `n_hooks`, `n_micro`, `coverage_ratio = sum(clip_durations)/duration_s`;
   - numero di fasce temporali distinte toccate (dividere durata in bucket da 15 min o 20 min secondo tabella);
   - gap massimo tra clip consecutive;
   - lista di argomenti/topic duplicati;
   - report testuale/JSON e exit code 1 se sotto soglia.
4. Output esempio:
   ```json
   {
     "video_id": "eaAHXmTPJEA",
     "duration_s": 5280,
     "clips": 6,
     "hooks": 2,
     "micros": 2,
     "min_clips": 20,
     "buckets_covered": 2,
     "max_gap_min": 47,
     "status": "COVERAGE_INSUFFICIENT",
     "missing_buckets": ["45:00-60:00", "60:00-75:00", "75:00-88:00"]
   }
   ```
5. Integrarlo come gate automatico in `build_payloads.py` prima di scrivere i payload; l'override `--allow-low-coverage` deve stampare warning e salvare il motivo nell'output/README.

### Fase C — Workflow editoriale per interviste lunghe

1. Aggiornare la procedura in `docs/operations/media-clip-discovery-and-review.md`:
   - leggere il digest completo (non solo i primi blocchi);
   - mappare il video in capitoli/argomenti prima di scegliere;
   - produrre un elenco di candidate clip per fascia temporale;
   - eseguire `audit` prima del submit;
   - per video > 45 min, mostrare il conteggio e il report all'utente se non si raggiunge la soglia o se si vuole un taglio più selettivo.
2. Se l'utente vuole poche clip nonostante il gate, salvare la scelta esplicita (`--allow-low-coverage` + nota nel README) così resta auditabile.

### Fase D — Test e verifica

1. Test unitari con trascritto sintetico:
   - 10 min con 2 clip → `COVERAGE_INSUFFICIENT`;
   - 88 min con 6 clip (caso Yaya iniziale) → `COVERAGE_INSUFFICIENT` con `missing_buckets`;
   - 88 min con 40 clip (caso Yaya finale) → `OK`;
   - gap > 20 min → warning/blocco;
   - topic duplicato → segnalazione.
2. Eseguire l'audit sui due editoriali Yaya:
   ```bash
   python3 ops/tools/clips_audit_coverage.py --job-dir ops/jobs/clips_20261216 --video-id eaAHXmTPJEA --editorial editorial/yaya-eaAHXmTPJEA.json
   # atteso: OK (40 clip, 9 hook, 9 micro)
   python3 ops/tools/clips_audit_coverage.py --job-dir ops/jobs/clips_20261216 --video-id eaAHXmTPJEA --editorial output/yaya-eaAHXmTPJEA.base.json
   # atteso: COVERAGE_INSUFFICIENT (6 clip iniziali)
   ```
3. Verificare che la build di un futuro batch non possa passare sotto soglia senza override esplicito.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Esiste un audit di copertura con soglie per durata, fasce temporali e gap massimo.
- [x] Il caso Yaya iniziale (10 segmenti su ~88 min) viene bloccato con `COVERAGE_INSUFFICIENT`.
- [x] Il caso Yaya finale (40 clip, 9 hook, 9 micro) passa con `OK`.
- [x] Il gate è integrato nel builder canonico e documentato nella procedura operativa.
- [x] Test automatici su soglie, bucket e topic duplicati verdi.
- [x] Ogni eventuale override è registrato nel README/output con motivazione.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
