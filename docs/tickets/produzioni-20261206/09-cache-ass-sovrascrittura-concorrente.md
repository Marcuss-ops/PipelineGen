# Cache sottotitoli `.ass` per clip+lingua: scene concorrenti si sovrascrivono e l'upload non corrisponde all'hash

**Status:** RESOLVED con verifica di hash e test di concorrenza
**Priority:** P1 (due job falliti al render; possibile pubblicazione con sottotitoli sbagliati)
**Area:** Localization / subtitle adapter / cache artefatti
**Observed:** 2026-12-06, run `produzioni-20261206`
**Job:** `job_1796545664967499894_65140eb3` (Contorno `r9`) e il Riina Jr della
stessa tornata (`r12`)
**Payload:** `ops/jobs/produzioni-20261206/` (serie con testi verbatim)

## Problema

Due job si sono fermati al render con un asset rifiutato perché l'hash del
contenuto non corrispondeva a quello registrato. Il messaggio è lo stesso in
entrambi i casi: asset locale caricato con hash diverso dal contenuto.

## Causa

Lo stesso `clip_id` compare in più scene con **cue sottotitoli diversi**. Il
compilatore ASS scriveva in una cache con nome deterministico
`<clipID>.<lingua>.ass`:

```go
// Deterministic per-(clip, language) filename: re-compiling the same plan
// idempotently overwrites the same artifact (no hash-in-name churn).
localPath := filepath.Join(outDir, fmt.Sprintf("%s.%s.ass", in.ClipID, lang))
```

Due render concorrenti dello stesso clip con testi diversi scrivevano lo stesso
file: il primo calcolava l'hash e avviava l'upload, il secondo sovrascriveva il
file in mezzo, e il byte-stream caricato non corrispondeva più all'hash atteso.

## Correzione applicata

- `eaf18ef83` — `fix(localization): isolate subtitle artifacts by content`:
  il nome del file include i primi 16 caratteri dello SHA-256 del contenuto
  (`<clipID>.<lingua>.<sha16>.ass`), quindi due scene non possono più pestarsi.
  La sostituzione resta atomica (write temp + rename).
- Test aggiornato: `subtitle_multilingual_e2e_test.go` accetta il nome
  content-addressed e continua a verificare che il testo sorgente non finisca
  nell'ASS.
- Pre-commit gate del pacchetto verde (`go build`, `go vet`).

## Impatto

- Due job hanno consumato render e sono falliti sull'ultimo miglio.
- Il pattern poteva produrre sottotitoli appartenenti alla scena sbagliata,
  non solo un errore di hash.

## Residuo aperto

L'hash viene verificato al momento dell'upload, non prima della compilazione:
un futuro errore di questo tipo arriva tardi. Vale la pena calcolare l'hash e
verificarlo leggendo il file appena scritto prima di accodare il lavoro.

## Criteri di accettazione

- [x] Il nome del file ASS dipende dal contenuto.
- [x] Test e2e aggiornato.
- [x] Test di concorrenza: `TestSubtitleCompilerIsolatesConcurrentScenesOfTheSameClip`
      compila due set di cue dello stesso clip con 16 worker e verifica due file
      e due hash distinti.
- [x] La verifica dell'hash avviene prima dell'upload: `SubtitleWire.Wire`
      ri-hasha il file su disco e fallisce nominando il percorso se il digest
      dichiarato non coincide.

## Verifica strutturale aggiunta

`SubtitleWire.Wire` ri-hasha il file su disco e fallisce se non coincide con
l'artefatto registrato, quindi una sovrascrittura concorrente non può più
pubblicare un hash che descrive un altro contenuto. Il test
`adapters/subtitle_concurrency_test.go` esegue 16 worker su due set di cue.
