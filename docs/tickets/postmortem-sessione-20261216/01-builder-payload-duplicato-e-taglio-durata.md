# Ticket 01 — Builder payload duplicato per job e arrotondamento durata oltre il limite (hook 16 s > 15 s)

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P1
**Area:** pipeline clip editoriali (`ops/jobs/*/build_payloads.py`, payload `POST /api/clips/process`)
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Nel job `bugalalla-SEe2YzbubDQ` (job API `job_1797410804423010337_42128f31`) l'hook 3 era dichiarato nell'editoriale come `30:04`–`30:18` (14 s, limite 15 s). Dopo lo snap ai cue e la conversione in `MM:SS`, l'output conteneva:

```text
hook_  3 30:03-30:19 16s Bugalalla Crime deve essere finita entro la settimana
```

Il controllo post-build ha trovato `BAD [...]` con durata 16 s > 15 s. Il builder stampava inoltre avvisi fuorvianti:

```text
bugalalla-GNxDNM72Hk4: 19 segmenti ... | 3 dichiarata 14s, tagliata a 14s (max 15s); 2 dichiarata 13s, tagliata a 15s (max 15s)
bugalalla-SEe2YzbubDQ: 16 segmenti ... | 2 dichiarata 15s, tagliata a 13s (max 15s); 3 dichiarata 14s, tagliata a 15s (max 15s)
```

Causa immediata: la copia di `build_payloads.py` in `ops/jobs/bugalalla_garlasco_20261216/` era stata copiata da `ops/jobs/corona_garlasco_7_20261215/build_payloads.py`, che **non contiene** `round_end_down()` (presente invece in `ops/jobs/clips_20261216/build_payloads.py`). Dopo lo snap:

- `start = 30:03.19`, `end = 30:18.59` → durata 15,40 s > 15 s;
- il codice cercava un `end` interno entro `start + limit + 0.5` e sceglieva `30:18.59` (ancora oltre il limite);
- l'arrotondamento finale a secondi interi produceva `30:03`–`30:19` = **16 s**.

Dopo il fix locale (`round_end_down` applicato dopo il taglio, prima della formattazione `MM:SS`) il rebuild ha prodotto `30:03-30:18` = 15 s e il controllo su tutti i 65 segmenti dei 3 payload ha restituito `BAD []`.

Evidenza del drift:

```bash
diff -u ops/jobs/corona_garlasco_7_20261215/build_payloads.py ops/jobs/bugalalla_garlasco_20261216/build_payloads.py
# mostra l'aggiunta di round_end_down() e la riga "end = round_end_down(end, start, limit)"
grep -R "round_end_down" -n ops/jobs
# clips_20261216 e bugalalla_garlasco_20261216 sì; corona_garlasco_7_20261215 no
```

---

## 2. Causa radice

1. **Duplicazione del builder:** ogni job ha una copia completa di `build_payloads.py` (fetch, digest, build, verify sono tutti copiati). Un fix applicato in un job non si propaga agli altri; il job successivo ha ereditato una copia vecchia.
2. **Validazione solo prima dell'arrotondamento:** il limite veniva controllato su secondi float, poi start/end venivano arrotondati a `MM:SS` interi senza ricontrollare `end - start <= limit`. Con `.5` sfavorevoli si guadagnava 1 s.
3. **Soglia `cap + 0.5`:** il builder accettava un end di cue fino a mezzo secondo oltre il limite, peggiorando l'overshoot.
4. **Avviso invece di errore:** durate fuori limite vengono stampate come warning e corrette in modo approssimato, non bloccano la build; nessun test automatico copre il boundary di arrotondamento.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.** Il builder deve essere uno solo, versionato e testato; i job devono contenere solo dati (editoriale, sorgenti, output). Continuare a copiare lo script rende impossibile garantire che tutti i batch rispettino i limiti.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Estrarre il builder canonico

1. Creare un modulo/CLI condiviso, per esempio `refactored/ops/tools/clips_payload_builder.py` (oppure `refactored/scripts/clips_payload_builder.py`), con le funzioni oggi duplicate:
   - `sec(ts)`, `mmss(s)`, `cues(group, vid)`, `snap(t, starts, ends, duration)`, `round_end_down(end_s, start_s, limit)`, `build(path)`, `main()`.
2. Spostare nel modulo anche le utility di supporto usate dai job: `fetch_transcripts.py`, `make_digests.py`, `find_cues.py`/`show_cues.py`, `verify.py`, `verify_indexed.py` (vedi ticket 07 e 08).
3. Lasciare in ogni `ops/jobs/<job>/build_payloads.py` solo un wrapper minimo:
   ```python
   #!/usr/bin/env python3
   import sys, pathlib
   sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "tools"))
   from clips_payload_builder import main
   if __name__ == "__main__":
       main()
   ```
   oppure invocare direttamente la CLI condivisa dalla documentazione operativa.
4. Scegliere una regola di risoluzione percorso: il builder deve ricevere `--job-dir` (default directory corrente) e leggere `editorial/`, `transcripts/`, scrivere `payloads/` e `output/` sotto quel job.

### Fase B — Correggere il calcolo della durata

1. In `add()` applicare il limite con questa sequenza esatta:
   ```python
   start = snap(sec(item["start"]), starts, ends, duration)
   end = snap(sec(item["end"]), starts, ends, duration)
   start = max(0.0, min(start, duration))
   end = max(0.0, min(end, duration))
   if end - start < MIN_S:
       end = min(duration, start + MIN_S)
       if end - start < MIN_S:
           start = max(0.0, end - MIN_S)
   if end - start > limit:
       cap = start + limit
       inner = [e for e in ends if start + MIN_S <= e <= cap]
       end = max(inner) if inner else cap
   end = round_end_down(end, start, limit)
   dur = end - start
   ```
2. `round_end_down` deve essere:
   ```python
   def round_end_down(end_s, start_s, limit):
       start_r = int(round(start_s))
       end_r = int(round(end_s))
       if end_r - start_r > limit:
           end_r = start_r + limit
       return float(end_r)
   ```
3. Dopo la formattazione `start_fmt = mmss(start)`, `end_fmt = mmss(end)`, eseguire una **validazione fail-closed** sulla coppia formattata:
   ```python
   dur_r = sec(end_fmt) - sec(start_fmt)
   if dur_r < MIN_S or dur_r > limit:
       raise SystemExit(f"{vid} {item_id}: durata finale {dur_r}s fuori [{MIN_S},{limit}]")
   ```
   Se la build fallisce, non deve esistere payload scritto per quel job (scrivere prima in memoria e salvare solo dopo la validazione di tutti i segmenti).
4. Correggere il messaggio di warning: riportare la durata dichiarata e quella finale **dopo arrotondamento**; non usare `cap + 0.5`.

### Fase C — Backfill e pulizia copie storiche

1. Elencare tutte le copie:
   ```bash
   find ops/jobs -name build_payloads.py -print
   ```
2. Sostituire le copie con wrapper al modulo canonico (o correggere almeno `ops/jobs/corona_garlasco_7_20261215/build_payloads.py` con lo stesso blocco `round_end_down` e la validazione).
3. Verificare che i payload già inviati rispettino i limiti senza rigenerarli se non necessario:
   ```bash
   python3 ops/tools/clips_payload_builder.py --validate-job ops/jobs/bugalalla_garlasco_20261216
   python3 ops/tools/clips_payload_builder.py --validate-job ops/jobs/clips_20261216
   python3 ops/tools/clips_payload_builder.py --validate-job ops/jobs/corona_garlasco_7_20261215
   ```
4. Aggiungere test automatici in `ops/tools/tests/test_clips_payload_builder.py` (pytest/unittest):
   - editoriale con `start=30:04`, `end=30:18`, cue che fanno snap a `30:03.19`–`30:18.59`, limite 15 → atteso `30:03`–`30:18`, durata 15;
   - snap con `.6` su end → mai oltre limite;
   - clip principale 40 s, hook 15 s, micro 15 s;
   - durata < 4 s dopo snap → espansa a 4 s oppure errore;
   - editoriale che supera il limite → `SystemExit` e nessun payload scritto;
   - `round_end_down` per limiti 40 e 15.
5. Documentare in `docs/operations/media-clip-discovery-and-review.md` (o nel README della cartella job) che il builder è unico e che ogni job usa solo editoriali.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Esiste un solo file con la logica di build; le cartelle job contengono solo wrapper o chiamano la CLI condivisa.
- [x] `python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/bugalalla_garlasco_20261216` rigenera 65 segmenti con zero violazioni (`clips <= 40`, `hook/micro <= 15`, `>= 4`).
- [x] Test automatici del boundary di arrotondamento verdi.
- [x] Il payload `bugalalla-SEe2YzbubDQ` ha hook 3 `30:03`–`30:18` (15 s) e non 16 s.
- [x] Le copie storiche (almeno `corona_garlasco_7_20261215`, `clips_20261216`) non contengono più il bug o sono state sostituite dal wrapper.
- [x] Nessun ticket futuro può divergere: `grep -R "def round_end_down" ops/jobs` restituisce al massimo il wrapper/modulo canonico.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
