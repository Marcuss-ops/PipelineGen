# Ticket 07 — Helper di ispezione cue/editoriale ad hoc non testati e quoting annidato

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** utility operative clip (`show_cues.py`, `find_cues.py`, `inspect_outputs.py`), uso di `with-velox-auth`, documentazione comandi
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Durante la selezione dei 3 video Bugalalla sono stati creati più script usa-e-getta nella cartella job:

1. **`show_cues.py` — range interpretati come secondi e filtro sbagliato.**
   Prima versione:
   ```python
   x, y = a.split("-")
   a0, b0 = float(x), float(y)
   ...
   if s >= a0 and e <= b0:
       print(...)
   ```
   Invocato con `python3 show_cues.py GNxDNM72Hk4 34.4-35.6` (intendendo 34:24–35:36) non stampava **nessuna cue**, perché `34.4-35.6` veniva letto come 34,4–35,6 **secondi** e perché il filtro richiedeva che la cue fosse completamente contenuta nell'intervallo (le cue erano più lunghe o a cavallo del bordo). È stato corretto in:
   ```python
   if s < b0 and e > a0:
   ```
   e chiamato con secondi assoluti (`2065-2105` = 34:25–35:05), ma la UX resta fragile: nessun supporto `MM:SS`, nessun test, nessun messaggio se il range non matcha.

2. **Errori di quoting/heredoc dentro `with-velox-auth`.**
   L'esecuzione di Python inline con heredoc annidato dentro:
   ```bash
   ./scripts/with-velox-auth bash -c 'cd ... && python3 - <<'"'"'PY'"'"'
   ...
   PY'
   ```
   ha causato problemi di quote stripping e un `SyntaxError` Python:
   ```text
   SyntaxError: f-string expression part cannot include a backslash
   ```
   (l'espressione conteneva `x.get(\"clip_id\")` dentro una f-string). Inoltre lo stesso pattern rende difficile passare argomenti e mantenere exit code corretti.

3. **Script di controllo creati a mano**: `inspect_outputs.py`, `find_cues.py`, `show_cues.py` non hanno test né gestione errori; `inspect_outputs.py` è servito solo a scoprire l'hook da 16 s (ticket 01). Ognuno ripete parsing di trascritti/cue.

---

## 2. Causa radice

1. **Nessuna utility canonica per cue**: ogni sessione riscrive parser di timestamp, ricerca frase e visualizzazione intervalli, con formati diversi (secondi, `MM:SS`, `HH:MM:SS`) e senza test.
2. **Uso di comandi inline complessi** dentro `scripts/with-velox-auth bash -c '...'`: il quoting a più livelli (shell → bash -c → heredoc → Python f-string) non è sicuro e non è documentato come anti-pattern.
3. **Nessuna validazione dell'output**: uno script che non stampa nulla (per filtro sbagliato) viene scoperto solo rileggendo il codice; manca un exit code di “nessun match”.

---

## 3. Serve un cambiamento strutturale?

**SÌ (utilità condivisa).** Basta un solo strumento testato per cue e un pattern documentato per eseguire Python autenticato; non servono script Python per job.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Utility canonica `ops/tools/clip_cues.py`

1. Creare `refactored/ops/tools/clip_cues.py` con funzioni pure e CLI:
   ```bash
   python3 ops/tools/clip_cues.py --transcript ops/jobs/<job>/transcripts/<group>/<vid>.json \
     range 34:10-35:20
   python3 ops/tools/clip_cues.py --transcript ... find "Chi ha chiamato casa"
   python3 ops/tools/clip_cues.py --transcript ... around 21:46 --window 15
   python3 ops/tools/clip_cues.py --transcript ... validate-editorial ops/jobs/<job>/editorial/<group>-<vid>.json
   ```
2. Parser timestamp unico:
   - accetta `SS`, `SS.s`, `MM:SS`, `HH:MM:SS`;
   - funzione `parse_ts(s) -> float` con test su `"34:25"`, `"2065"`, `"34.4"` ambiguo: documentare che senza `:` è secondi (oppure richiedere suffisso), ma i range CLI usano sempre `MM:SS` o `HH:MM:SS`;
   - intervallo `range`: includere per default cue che **si sovrappongono** (`start < b and end > a`), con opzione `--contained` per il comportamento precedente;
   - `find`: stampa `vid [MM:SS.mm-MM:SS.mm] testo`, exit 1 se nessun match;
   - `around`: prende un timestamp e stampa ±N secondi;
   - `validate-editorial`: verifica che ogni `start`/`end` dell'editoriale cada entro durata trascritto, che start < end, che durata ≤ limite per tipo (40/15/15) e segnala sovrapposizioni; exit 1 su violazioni.
3. Output macchina `--json` per integrazione con altri script; output umano leggibile di default.
4. Test unitari in `ops/tools/tests/test_clip_cues.py`:
   - range `34:10-35:20` su trascritto finto restituisce le cue che si sovrappongono;
   - `find` trova frase con apostrofi/accenti e restituisce timing;
   - timestamp `00:00`, `59:59`, `1:02:03`, secondi decimali;
   - nessun match → exit 1;
   - `validate-editorial` rileva durata > limite e start > end.

### Fase B — Pattern sicuro per eseguire Python autenticato

1. Documentare in `docs/operations/media-clip-discovery-and-review.md` e/o README operativo:
   - **preferire file di script**:
     ```bash
     refactored/scripts/with-velox-auth python3 ops/tools/clip_cues.py ...
     ```
     oppure:
     ```bash
     ./scripts/with-velox-auth bash ops/jobs/<job>/script.sh
     ```
   - se serve uno snippet Python, scriverlo in un file temporaneo o usare `bash -s` con heredoc quotato **esterno** al wrapper:
     ```bash
     ./scripts/with-velox-auth python3 -c 'import os; print(bool(os.environ["VELOX_ADMIN_TOKEN"]))'
     ```
   - **vietare** il pattern `with-velox-auth bash -c '... python3 - <<'"'"'PY'"'"' ...'` su più livelli con f-string contenenti quote/backslash.
2. Aggiungere una nota esplicita: non mettere mai backslash in espressioni f-string dentro heredoc; usare variabili intermedie o `.format()`/`%`.
3. Eventualmente aggiungere a `scripts/with-velox-auth` supporto a `--` e a `-s`? Non necessario; il fix è di documentazione/uso.

### Fase C — Sostituire gli helper di job

1. Rimuovere o sostituire `show_cues.py`, `find_cues.py`, `inspect_outputs.py` nei job con chiamate al tool canonico (o lasciarli come wrapper minimo).
2. Aggiungere a `clips_wait`/builder un check durata post-build (ticket 01) così non serve un `inspect_outputs.py` ad hoc per scoprire violazioni.

### Fase D — Verifica

```bash
python3 ops/tools/clip_cues.py --transcript ops/jobs/bugalalla_garlasco_20261216/transcripts/bugalalla/SEe2YzbubDQ.json range 21:43-22:29
# deve stampare la cue "Chi ha chiamato casa K alle 17:27?"
python3 ops/tools/clip_cues.py --transcript ops/jobs/bugalalla_garlasco_20261216/transcripts/bugalalla/GNxDNM72Hk4.json find "vicina di casa"
# deve stampare timing ~39:06
```

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Esiste `ops/tools/clip_cues.py` con range (overlap), find, around, validate-editorial e test verdi.
- [x] I range in `MM:SS` funzionano e non restituiscono vuoto per cue a cavallo del bordo.
- [x] Nessun helper cue copiato nei job (o solo wrapper).
- [x] La documentazione vieta il quoting annidato con heredoc e mostra i pattern sicuri.
- [x] I comandi di verifica sopra restituiscono le cue attese con exit 0.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
