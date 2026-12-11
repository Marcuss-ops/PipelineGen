# 12 — `window_past_source`: una durata non allineata al frame brucia il render in pubblicazione

**Data:** 2026-12-09
**Priorità:** P1 (render completo buttato, resubmit manuale)
**Osservato durante:** payload `totti-ilary-20261209-glitch-r9`
**Area:** certificazione durata clip / `finaljob` prepare / preflight
**Stato:** risolto nel codice (`6eb76589b`, 2026-12-10 06:57; riconciliazione
runtime delle durate all'handoff in `d177b02c1`, 2026-12-11) e presente nel
binario in esecuzione dal riavvio delle **08:13** del 2026-12-10 (tree pulito,
`git_dirty=false`). **Prova live ancora aperta:** il run r11 (07:12) è partito
prima del riavvio e non contiene la clip da 75.010 ms, quindi il fix non è
stato esercitato (§7).

---

## 1. Cosa è successo

Il job `job_1796850080685967373_29a4e62f` ha completato testo, TTS, 96/96 scene
e il render locale. In `PUBLISHING_DOCUMENTS` il final job remoto ha rifiutato
il segmento 55:

```text
prepare final_job segment "segment-0055" from asset
"b4849dd5…" role "clip" at 0us for 75000000us:
LOCAL_ENCODE_FORBIDDEN: segment "segment-0055" asset
final-fragment-752c2d80… is not copyable (window_past_source)
```

La clip è `yt_kjV3iAPKTik_307_383_v1`, durata di catalogo **75.010 ms**. Il
frammento localizzato con overlay e sottotitoli è di **75.000 ms**: a 24 fps
sono 1.800 frame esatti, mentre 75.010 ms sono 1.800,24 frame. Il payload
dichiara la durata intera della sorgente (75.010 ms) e il final job prova a
copiare 75.000 ms da un frammento che finisce 10 ms prima.

Il preflight API era verde: `duration_ms` coincideva con il catalogo e
`assembly_ready=true`. Il difetto non è nel payload, è nel fatto che la durata
certificata non è sulla griglia frame.

## 2. Impatto

- Un render completo (96 scene) e ~45 minuti di coda bruciati.
- Il resubmit ha richiesto di cambiare una clip e rigenerare il payload: il
  testo delle altre 95 scene è stato rifatto.
- L’errore arriva solo alla pubblicazione, dopo il costo maggiore.

## 3. Proposta

1. **Certificare la durata sulla griglia frame** quando l’asset viene misurato:
   `duration_ms = floor(duration_ms * fps / 1000) * 1000 / fps`. Per 75.010 ms
   a 24 fps diventa 75.000 ms; la finestra richiesta non supera più la sorgente.
2. **Preflight**: segnalare (warning bloccante) ogni clip la cui durata non è
   un multiplo esatto del frame, invece di lasciarla passare fino al final job.
3. **Final job**: se il frammento è più corto della finestra dichiarata di meno
   di un frame, clampare all’ultimo frame completo e registrare la durata
   effettiva nel receipt, invece di rifiutare l’intero run.

## 4. Criteri di accettazione

- [x] Una clip da 75.010 ms a 24 fps viene certificata come 75.000 ms, oppure
      normalizzata con durata frame-aligned.
- [x] Il preflight rifiuta o avvisa su durate non frame-aligned (`FRAME_ALIGNMENT`).
- [x] Nessun `window_past_source` per uno scarto inferiore a un frame.
- [x] Test: finestra da 1.800 frame su asset da 1.800 frame accettata dal gate
      copy; scena da 75.010 ms clampata a 75.000 ms.

## 5. Evidenza

- Job fallito: `job_1796850080685967373_29a4e62f`.
- Log: `ops/jobs/totti_ilary_20261209/submit-r9.log`.
- Payload corretto: `totti-ilary-20261209-glitch-r9.generate.json` (clip
  sostituita con `yt_2pj0Qx8wgHA_0_58_v1`, 58.000 ms).
- Resubmit: `job_1796852675330831666_9fd0adf2`.

## 6. Fix implementato (`6eb76589b`)

1. **Certificazione frame-aligned.** `FrameAlignedDurationUSFloor` /
   `FrameAlignedDurationMSFloor` (`internal/kernel/media/frame_time.go`)
   convertono 75.010 ms a 24 fps in 1.800 frame / 75.000 ms. Il final job usa
   `finalJobAssetGridExtentUS`, che limita la durata certificata all'ultimo
   frame realmente presente anche quando il catalogo riporta il residuo del
   container.
2. **Clamp senza encode.** `AlignFinalJobSegmentSourceWindows` non conserva più
   un frame in più della sorgente: riduce il placement ai frame certificati e
   sposta indietro i successivi, mantenendo la traccia contigua. La copertura
   video lascia al muxer il solo hold finale `< 1/24 s`, già ammesso da
   `FinalJobValidateVideoCoverage`; non chiede più al preparer un frame che non
   esiste.
3. **Preflight.** `FRAME_ALIGNMENT` è un warning per ogni clip la cui durata
   non è multipla del frame a 24 fps, con la durata che il final job userà.

Test verdi: `go test ./internal/kernel/media/`,
`go test ./internal/capabilities/scripts/`,
`go test ./internal/capabilities/scripts/finaljob/...`,
`go test ./internal/capabilities/script/`,
`go test ./internal/platform/media/finaljob/...` e `go vet` sui pacchetti
   toccati.
4. **Riconciliazione all'handoff (`d177b02c1`).** Il compilatore del piano
   (`internal/capabilities/scripts/finaljob/final_job_compiled_plan_assets.go`)
   riconcilia le durate runtime prima di costruire il piano e rifiuta le
   finestre che superano la sorgente. È una seconda barriera rispetto al clamp
   frame-aligned, non un sostituto del preflight.

## 7. Esito operativo 2026-12-10 — r9b, r10, r11

| Run | Job | Esito |
|---|---|---|
| r9 | `job_1796850080685967373_29a4e62f` | **FAILED** in `PUBLISHING_DOCUMENTS`: `window_past_source` sulla clip `yt_kjV3iAPKTik_307_383_v1` (75.010 ms) |
| r9b | `job_1796852675330831666_9fd0adf2` | **SUCCEEDED** alle 22:12, Drive `1YwxjQB5mzx-kD84PSE-ezNDrEmPMSUEF`; clip sostituita con `yt_2pj0Qx8wgHA_0_58_v1` (58.000 ms) |
| r10 | `job_1796850093878810309_da2055ac` | **SUCCEEDED** alle 21:52, Drive `13xHlWcxy6ufrneDPBldCQl8md6rWkgwP`; set di clip nuovo, senza la sorgente da 75.010 ms |
| r11 | `job_1796885354470271666_b5ca8d46` | **SUCCEEDED** alle 07:12 del 2026-12-10: 23:18 di wall, master 29:44, Drive `1Z6uVoJt-O_tvanTG2AQKGt3x14FRhAVO`; 56 segmenti, 24 clip, glitch `amount 0.12` |

Il r11 (taglio asciutto della r10) conferma che la pipeline arriva alla
consegna senza `window_past_source`, ma **non è una prova del fix**: nel suo
payload la clip da 75.010 ms non c'è (dell'album `yt_kjV3iAPKTik` resta solo
`yt_kjV3iAPKTik_36_51_v1`). Il clamp frame-aligned non è stato esercitato.

Al 2026-12-10 08:13 il Producer è stato riavviato su un albero pulito che
include `6eb76589b`, quindi la prova non richiede più un deploy. Serve una
delle due run:

1. replay del payload r9
   (`ops/jobs/totti_ilary_20261209/totti-ilary-20261209-glitch-r9.generate.json`);
2. payload minimo con `yt_kjV3iAPKTik_307_383_v1` a 75.010 ms: la durata
   certificata deve scendere a 75.000 ms (1.800 frame a 24 fps) e il final job
   non deve rifiutare la finestra.

## 8. Difetto collaterale del poller — `AWAIT_DELIVERY` non esportata

Osservato in `submit-r9b.log:15` e `submit-r10.log:15`:

```text
_: line 117: AWAIT_DELIVERY: unbound variable
```

Non è il `window_past_source`: è il ramo `SUCCEEDED` di
`scripts/submit-and-poll.sh`. Il poller gira dentro
`scripts/with-velox-auth bash -c '…'`; `AWAIT_DELIVERY` era impostata nello
script padre ma non esportata, e con `set -u` la subshell moriva appena il job
passava a `SUCCEEDED`, prima di stampare `drive_file_id`. Effetto: un job
consegnato sembrava fallito (r9b e r10 sono poi stati verificati a mano).

Fix nel working tree (2026-12-10): `export AWAIT_DELIVERY` dopo la
validazione, con il commento sul perché.

```bash
cd refactored
bash -n scripts/submit-and-poll.sh   # OK
```

**Limite della verifica:** il percorso di successo non è ancora passato
end-to-end. Il r11 è stato lanciato con un timeout di polling più corto della
durata del job: il log finisce con `timeout in attesa del job` alle 06:53,
mentre il job è arrivato a `SUCCEEDED` alle 07:12. Serve un job che termini
dentro la finestra di polling per vedere il riepilogo con `drive_file_id`.
