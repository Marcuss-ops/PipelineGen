# 10 — `editorial_runtime_cert.sh` è specifico per Albano: va generalizzato, non duplicato

**Stato:** IN CORSO — script generalizzato, esecuzione runtime da fare
**Priorità:** P1 (senza generalizzazione non si certificano i 12 casi a livello runtime)
**Componente:** `tests/operational/editorial_runtime_cert.sh`, `tests/operational/lib/common.sh`
**Riferimento:** `refactored` @ `059cb69aa`

## 1. Sintomo

Lo script accetta `--payload` e `--label`, quindi sembra generico, ma le asserzioni sono
hardcoded su un solo caso:

```bash
$ grep -n "Al Bano\|Romina\|Ylenia\|1970, 1984\|RT001-LANG-IT" tests/operational/editorial_runtime_cert.sh
15:#   RT001-NER-MAIN        Al Bano + Romina Power extracted
17:#   RT001-NER-YLENIA      Ylenia (Carrisi / Maria Sole) extracted
281:if jq -e 'index("Al Bano") != null ...'   # NER-MAIN
295:for group in '["Al Bano","Albano Carrisi","Al Bano Carrisi"]' ...
320:YLENIA=$(jq -r '... test("Ylenia"; "i") ...')
439:jq -e 'index("Romina Power") != null' <<<"$BOUND_PERSONS"
478:   OR LOWER(e.canonical_name) LIKE '%romina%'
```

Inoltre:

- `RT001-IMG-DRIVE` richiede un link Drive per **ogni** immagine selezionata
  (`grep -n "DRIVE_OK" ...`), ma con il contratto CAS-first la presenza in storage
  canonico è sufficiente e il link è opzionale.
- `MAX_TOTAL` ha default 700 e `MIN_TOTAL` viene dal payload: su un payload da 155 parole
  il controllo dei totali passa per caso, non per contratto.
- Se manca `--expect` non esiste un modo per dichiarare "questo caso non deve avere
  persone": il test negativo 12 non è esprimibile.

## 2. Obiettivo

Un solo script, un solo formato di evidenza (`report.json`, `REPORT.md`,
`contact-sheet.html`, `images/`, `full.json`), e **zero** aspettative nel codice.
Le aspettative arrivano da un file per caso, accanto al payload.

## 3. Soluzione, per filo e per segno

### Passo A — formato delle aspettative

Nuovo file per caso, per esempio
`docs/tickets/semantic-benchmark-20261212/corpus/expect/01-totti-it.expect.json`:

```json
{
  "language": "it",
  "scene_count": 4,
  "total_words": {"min": 140, "max": 190},
  "persons": ["Francesco Totti", "Ilary Blasi"],
  "aliases": {"Francesco Totti": ["Francesco Totti", "Totti", "Francesco"],
              "Ilary Blasi": ["Ilary Blasi", "Ilary", "Blasi"]},
  "expect_no_person": false,
  "other_entities": {"Roma": ["LOCATION"]},
  "dates": ["2005"],
  "images": {"drive_required": false, "required_persons_bound": ["Francesco Totti", "Ilary Blasi"]}
}
```

Lo script deriverebbe già `scene_count`, `total_words` dal payload; il file li dichiara
per rendere esplicito il contratto e per i casi negativi.

### Passo B — sostituire i controlli hardcoded

1. `RT001-NER-MAIN` → legge `expect.persons`.
2. `RT001-NER-YLENIA` → eliminato. Diventa `RT001-NER-ALIAS`: per ogni persona, ogni
   alias dichiarato deve esistere come menzione o come identità canonica.
3. `RT001-LANG-IT` → `RT001-LANG` con `expect.language`.
4. `RT001-DATES` → `RT001-DATES` con `expect.dates` (vuoto = NOT_RUN, non PASS).
5. `RT001-IMG-MAIN` → `expect.images.required_persons_bound`.
6. Nuovo `RT001-NEG-PERSON`: se `expect_no_person` è `true`, il numero di identità
   `PERSON` deve essere 0 e nessun ritratto deve essere bindato. È il controllo che oggi
   manca e che il caso 11 (Colosseo) violerebbe.

### Passo C — CAS-first

1. `RT001-IMG-VERIFIED` diventa: ogni asset selezionato ha `asset_id`, `content_sha256`,
   byte locali leggibili da `ffprobe` (w/h > 0) e un verdict `verified|accepted`.
2. `RT001-IMG-DRIVE` diventa `RT001-IMG-DELIVERY`:
   - se `images.drive_required == false` → PASS quando ogni asset è in CAS con hash
     corretto; `drive_link` assente non è FAIL, è `NOT_REQUIRED`.
   - se `drive_required == true` → ogni asset deve avere un URL pubblico.
3. `RT004-UPLOAD-METRIC` va allineato: il contatore degli upload confronta solo gli asset
   che hanno davvero un upload richiesto.

### Passo D — nessun default Albano

1. Se `--expect` non è fornito:
   - se il payload è quello Albano (path di default) → comportamento attuale, con warning
     `DEPRECATED default case`;
   - altrimenti → `exit 2`: `setup error: --expect richiesto per payload non Albano`.
2. Aggiornare l'header dello script con il nuovo contratto e gli esempi.
3. Aggiungere `--dry` con `--expect` per validare il file senza eseguire il job.

### Passo E — contact sheet (§13)

Estendere il generatore HTML già presente (`printf '<table>...'`, riga ~560) con le
colonne richieste:

`scena | entità canonica | menzione | query | immagine | provider | fonte | verifica
tecnica | verifica semantica | sha | selezione | motivo`

La colonna "motivo" deve riportare il `resolution_basis` della menzione e, se l'immagine
è stata esclusa, la ragione registrata dal catalogo. Senza questo, un ritratto sbagliato
non si vede.

### Passo F — matrice `media_mode` × `scope` × `required`

Il contratto delle immagini è già decisionale in tre punti diversi e nessun test li
copre insieme:

- `script_contract_seams.go:116` assegna la discovery a VidRush solo con
  `Enabled && PerScene()`; con `scope:"entity"` la discovery resta al piano semantico;
- `media_cert.go:73` lega `AllowCrossSceneAssetReuse` allo scope;
- `final_job_preflight_gate.go:42` ricava `imageRequired` dal solo audit.

Il runner deve quindi accettare `--matrix` e per ogni combinazione dichiarata nel file
di aspettative eseguire o dichiarare `NOT_RUN`:

| `media_plan.mode` | `scope` | `required` | Risultato atteso |
|---|---|---|---|
| `hybrid` | `entity` | `true` | immagini per identità, condivise tra scene |
| `hybrid` | `per_scene` | `true` | immagini per scena, nessun riuso |
| `stock_only` | `entity` | `false` | ritratti sopra lo stock, assenza ammessa |
| `stock_only` | `per_scene` | `true` | ritratti distribuiti, obbligo rispettato |
| disabilitato | — | — | zero ricerche, zero errori |

Vincoli:

1. Lo stesso testo, la stessa lingua, lo stesso seed editoriale: cambia solo la
   combinazione.
2. Il caso `disabilitato` non deve produrre né ricerche né `IDENTITY_NOT_FOUND`.
3. `required:true` senza binding = FAIL; `required:false` senza binding = PASS con
   `NO_IMAGE_NEEDED`. Oggi la distinzione esiste in `ImageOutcome`
   (`ports/metrics/metrics.go:153`) ma nessun controllo di certificazione la usa.
4. La matrice è **dichiarativa**: se una combinazione non è eseguita, il report dice
   `NOT_RUN`, mai PASS.

### Passo G — un controllo di processo

1. Ogni caso eseguito deve produrre `checks.ndjson` con `PASS/FAIL/NOT_RUN` e un `reason`.
2. `NOT_RUN` non conta come PASS e non blocca l'exit 0? No: **blocca**. Un caso con
   controlli non eseguiti deve uscire con 3 (nuovo codice) e essere visibile in report.
3. Nessun controllo può essere saltato silenziosamente: se un campo del gold manca, il
   controllo è `NOT_RUN` e l'uscita è 3.

## 4. Criteri di accettazione

```bash
scripts/with-velox-auth bash tests/operational/editorial_runtime_cert.sh \
  --payload docs/tickets/semantic-benchmark-20261212/corpus/payloads/01-totti-it.generate.json \
  --expect  docs/tickets/semantic-benchmark-20261212/corpus/expect/01-totti-it.expect.json \
  --label totti-it
```

1. Lo script parte, esegue il preflight, genera `report.json` e la contact sheet con le
   nuove colonne.
2. Il caso Albano continua a funzionare con il suo expect file.
3. Il caso 12 produce `RT001-NEG-PERSON PASS` con zero identità e zero immagini bindate.
4. Con un gold incompleto l'uscita è 3, non 0.

## 5. Non obiettivi

- Non creare un secondo runner: si estende questo.
- Non eseguire job completi per ogni caso nella stessa sessione: un job alla volta, con
  preflight.
- Non rendere il Drive obbligatorio: il contratto è CAS-first.

## 6. Dipendenze

- Ticket 01/02: senza plate il preflight blocca i job.
- Ticket 09: lo scorer semantico misura l'output; questo ticket misura il runtime.

## Stato di avanzamento

- `--expect FILE` con schema unico; senza `--expect` solo il payload Albano funziona e stampa `DEPRECATED default case`, ogni altro payload esce 2.
- `RT001-NER-MAIN`, `RT001-NER-ALIAS`, `RT001-LANG`, `RT001-DATES`, `RT001-IMG-MAIN` leggono il file di aspettative; aggiunto `RT001-NEG-PERSON`.
- `RT001-IMG-DRIVE` sostituito da `RT001-IMG-DELIVERY`: CAS-first, Drive obbligatorio solo con `images.drive_required=true`.
- Colori della contact sheet estesi a 13 colonne (menzione, provider, fonte, verifica tecnica/semantica, selezione, motivo).
- `--matrix FILE` registra ogni combinazione dichiarata come `NOT_RUN`; exit 3 quando una check non è eseguita.
- 12 file `corpus/expect/*.expect.json` generati da gold + payload (`corpus/expect/generate_expect.py`).
- Verificato: `bash -n`, `--help`, `--dry` su 01 e 11 (no-person). **Non eseguito** un job runtime in questa sessione.
