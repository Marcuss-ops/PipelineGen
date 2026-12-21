# Risoluzione job YouTube Garlasco non terminati (21/12, 18:56Z)

Scope: tutti i job `youtube_clip.extract` con video ID riconducibili a
Garlasco che non erano `SUCCEEDED` (8 job). I 13 batch del 20/12 e della
mattina del 21/12 sono già risolti da job successivi secondo
`ops/jobs/failed-jobs-resolution-20261221/REPORT.md`.

| Job vecchio | Stato | Causa | Risoluzione |
|---|---|---|---|
| `job_1797872560972724218_d569317a` | RUNNING → **CANCELLED** | 118 `job_deferred`, 1.204 eventi: barriera di delivery in attesa di un indice che un probe `register=false` non crea | cancellato (stop del loop); sostituito da `job_1797879366746436420_ccea3496` **SUCCEEDED** |
| `job_1797873272255043196_cc930624` | FAILED | 1 segmento (56–96 s) con file locale non leggibile al taglio | sostituito da `job_1797879366746436420_ccea3496` **SUCCEEDED**, 3/3 clip; il 56–96 s ora fa 40,000 s / 19 MB |
| `job_1797873428618306732_d55db0ce` | CANCELLED | canary warm interrotto dopo la misura mirror | sostituito da `job_1797879366763200725_061513ff` **SUCCEEDED** |
| `job_1797873245347774852_fe8de4fa` | FAILED | `index_failed=2` sulla barriera, stessa causa probe/register=false | sostituito da `job_1797879366791658514_2d39a33f` **SUCCEEDED**, 3/3 clip |
| `job_1797872477785721893_e424dc5c` | FAILED | idem | idem |
| `job_1797872461513552597_b32b034f` | FAILED | guardrail atteso (ticket 24): `probe/register=false` con destinazione Drive | **atteso**, nessuna azione: il rifiuto è la prova che il guardrail funziona |
| `job_1797866215528815908_814a6afc` | FAILED | canary EOF negativo atteso (99:00:00 > durata sorgente) | **atteso**, nessuna azione |
| `job_1797845144758663869_24db4578` | FAILED | batch `X6caFkueZ_o`, 1 segmento su 12 (cookie yt-dlp transiente) | già risolto da `job_1797846602500995437_0f6943e0` **SUCCEEDED**, verificato |

## Causa radice e fix

`internal/capabilities/youtube/jobs/job_handler.go` applicava la barriera di
delivery anche ai job `probe=true` / `register=false`. Questi job non creano
righe `media_assets` né intent outbox (ticket 24), quindi lo snapshot della
barriera restava perennemente `pending`/`failed` sull'indice: il job veniva
differito a oltranza (`job_deferred`) o chiudeva con `index_failed`.

Fix `77ee35eeb`: `skipDeliveryBarrier = req.Probe || (req.Register != nil &&
!*req.Register)`. I job local-only ora chiudono `SUCCEEDED` subito dopo il taglio
locale, senza toccare Drive o l'indice. Test di regressione
`TestHandleJob_ProbeSkipsDeliveryBarrier` nel package `youtube/jobs`.

## Verifiche

- Deploy: `bin/pipelinegen` da `77ee35eeb`, `/health ok=true`, `git_dirty=false`.
- 3 canary risottomessi: 12 / 8 / 10 eventi, 0 `job_deferred`, tutti `SUCCEEDED`.
- FFprobe sul segmento prima fallito: `duration=40.000000`, `size=19901822`.
- `clips_verify.py --jobs-json jobs-v2.json --drive`: 6/6 job, 52 segmenti,
  **0 issue** (nessuna contaminazione del batch Garlasco).
- `go test ./internal/capabilities/youtube/...`: tutti verdi.
