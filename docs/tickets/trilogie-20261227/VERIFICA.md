# Registro delle prove

[Indice dei ticket](00-INDEX.md) · 26–27 dicembre 2026 · Orari UTC

## Perimetro

PipelineGen a d168ba015 durante i test, poi 3394caeea con sola formattazione di runner_fixed_render.go. RenderingGen locale a e6447a1. Le revisioni dei sorgenti non identificano automaticamente i binari in esecuzione. La CLI bin/velox riporta 186043609, con gc.go invariato fra quella versione e d168ba015. Il ramo locale al primo rilievo aveva quattro commit in più rispetto a origin/main. Verificare di nuovo prima del rilascio.

La query limita il registro agli invii precedenti alle 05:00 UTC del 27 dicembre e usa il suffisso verificato sui dodici progetti di questo batch. Per ripeterla dopo nuovi invii limitare gli ID alla tabella sotto. I contatori sono di job distinti, non di retry interni al worker.

```sh
python3 - <<'CHECK'
import sqlite3
db = sqlite3.connect("file:data/jobs/jobs.db.sqlite?mode=ro", uri=True)
for r in db.execute('''SELECT project, status, count(*) FROM jobs
  WHERE type='script.generate' AND project LIKE '%20261226' AND created_at < '2026-12-27T05:00:00Z'
  GROUP BY project, status ORDER BY project, status'''):
    print(*r)
CHECK
```

Per ciascun FAILED la classificazione segue il messaggio terminale di jobs.error. Fa eccezione Jake Paul EP02 con errore vuoto, attribuito tramite job_id nel journal. I ticket citati in tabella rappresentano il sintomo terminale prevalente, senza duplicare i conteggi per cause concorrenti. I CANCELLED restano separati perché lo stato da solo non dimostra chi li ha annullati. Il controllo dei payload riusciti ha visitato ricorsivamente job_payloads.payload, riscontrando 411 mappe overlay_categories con soli valori disabled.

## Ripartizione dei 25 fallimenti

- [TR-02](TR-02.md) · 1 · Riprendere la consegna dopo un errore di staging
- [TR-04](TR-04.md) · 2 · Recuperare una clip fallita senza riusare output incompleti
- [TR-07](TR-07.md) · 1 · Eliminare il panic e le collisioni degli ID di prewarm
- [TR-08](TR-08.md) · 2 · Verificare le sorgenti con lo stesso metodo della firma
- [TR-09](TR-09.md) · 2 · Preservare continuità e griglia GOP dopo gli overlay
- [TR-10](TR-10.md) · 1 · Unificare il calcolo della finestra fixed-media
- [TR-11](TR-11.md) · 1 · Validare i sottotitoli prima di impegnare le lane
- [TR-12](TR-12.md) · 5 · Validare la famiglia di animazioni sul pool effettivo
- [TR-13](TR-13.md) · 3 · Garantire una sorgente certificata per la scena c01
- [TR-14](TR-14.md) · 6 · Conservare la causa delle cancellazioni overlay
- [TR-15](TR-15.md) · 1 · Evitare la perdita del RenderJobID al ricongiungimento del DAG

## Riscontri sull’host

Comandi di controllo che limitano l’output ai segnali utili. Non esportare payload, URL firmati o ambiente dei processi.

```sh
go version -m bin/velox | grep vcs
git diff 186043609 d168ba015 -- cmd/velox/gc.go
journalctl --utc -u pipelinegen-gc --since '2026-12-27 04:33 UTC' --until '2026-12-27 04:36 UTC' | grep finalize-staging
journalctl --utc -u pipelinegen --since '2026-12-27 02:48 UTC' --until '2026-12-27 04:40 UTC' -o cat | grep -oE 'source policy is not configured|database is locked|configured workspace path is missing' | sort | uniq -c
journalctl --utc -u renderinggen-worker --since '2026-12-26 23:55 UTC' --until '2026-12-27 03:49 UTC' -o cat | grep 'yt_liMBK-GfGe0_1241_1280_v1' | grep -oEi 'lease_generation=[0-9]+|no space left on device|rendered elapsed_ms=[0-9.]+|missing Chronon bounded telemetry'
journalctl --utc -u renderinggen-artifact-keys --since '2026-12-27 04:45 UTC' --until '2026-12-27 04:47 UTC' | grep -o 'SQLSTATE 28P01'
```

## Test eseguiti

Il comando seguente ha restituito ok per tutti e sei i package. È una selezione di test esistenti. Non copre tutte le proposte o il Master di produzione.

```sh
go test ./internal/capabilities/scripts/finaljob ./internal/app/wiring/localizedrender ./internal/app/modules/script ./internal/platform/artifactstaging ./cmd/velox ./internal/platform/sqlite/outboxevents -run 'GOP|VerifyRuntimeAsset|LocalizedRenderClamps|Prewarm|PartialDir|SweepGC|ClaimNext' -count=1
```

Prova aggiuntiva [TR-01](TR-01.md) con go test -overlay su directory temporanee. Il test nuovo fallisce sul sorgente attuale, poi passa insieme ai due TestSweepGC con la guardia sperimentale. Nessuna patch applicata ai sorgenti di produzione.

## Registro cronologico

| Episodio | Job | Stato | Ticket sul fallimento |
|---|---|---|---|
| mayweather ep01 | `job_1798302456390236853_a903dd07` | FAILED | [TR-14](TR-14.md) |
| mayweather ep02 | `job_1798302469365211196_833d8abe` | FAILED | [TR-14](TR-14.md) |
| mayweather ep03 | `job_1798302485653715903_1eef4b87` | FAILED | [TR-14](TR-14.md) |
| jakepaul ep01 | `job_1798302501492374638_ca74f97a` | FAILED | [TR-14](TR-14.md) |
| jakepaul ep02 | `job_1798302514382132115_e4fab44c` | FAILED | [TR-09](TR-09.md) |
| jakepaul ep03 | `job_1798302528788008871_4398c136` | CANCELLED | — |
| bigu ep01 | `job_1798302540649574262_d33a9187` | FAILED | [TR-13](TR-13.md) |
| wack100 ep02 | `job_1798302553305559628_b36cc589` | FAILED | [TR-12](TR-12.md) |
| wack100 ep03 | `job_1798302565257803156_f55c7681` | FAILED | [TR-12](TR-12.md) |
| lilbaby ep01 | `job_1798302581522289133_329e6313` | FAILED | [TR-12](TR-12.md) |
| lilbaby ep02 | `job_1798302594132859552_ea6d2deb` | FAILED | [TR-12](TR-12.md) |
| lilbaby ep03 | `job_1798302606505238722_d4c70f8c` | FAILED | [TR-12](TR-12.md) |
| mayweather ep01 | `job_1798304609405905620_c6c52340` | FAILED | [TR-09](TR-09.md) |
| mayweather ep02 | `job_1798304610970995132_07910adc` | FAILED | [TR-13](TR-13.md) |
| mayweather ep03 | `job_1798304974859212134_14de8d4a` | FAILED | [TR-14](TR-14.md) |
| jakepaul ep01 | `job_1798304976309473304_20177bdd` | FAILED | [TR-11](TR-11.md) |
| jakepaul ep03 | `job_1798306522625485269_0c336aec` | FAILED | [TR-13](TR-13.md) |
| mayweather ep01 | `job_1798311787172470679_185f972d` | FAILED | [TR-08](TR-08.md) |
| jakepaul ep02 | `job_1798311793756003517_6993cdb2` | FAILED | [TR-08](TR-08.md) |
| bigu ep01 | `job_1798311828696603108_dce342f7` | FAILED | [TR-10](TR-10.md) |
| wack100 ep02 | `job_1798311830346541921_4bd08cba` | FAILED | [TR-07](TR-07.md) |
| wack100 ep03 | `job_1798311831680758747_c7b63c09` | FAILED | [TR-15](TR-15.md) |
| lilbaby ep01 | `job_1798311833100923309_72bc3466` | CANCELLED | — |
| lilbaby ep02 | `job_1798311834736350213_5ed91eff` | CANCELLED | — |
| lilbaby ep03 | `job_1798311836355525597_5e9689c0` | CANCELLED | — |
| mayweather ep02 | `job_1798311847432559064_f6c70bcc` | CANCELLED | — |
| mayweather ep03 | `job_1798311849546310030_035c8031` | CANCELLED | — |
| mayweather ep01 | `job_1798318019201618534_d90c077c` | FAILED | [TR-14](TR-14.md) |
| jakepaul ep02 | `job_1798318021587319027_d617887f` | CANCELLED | — |
| jakepaul ep01 | `job_1798318895281149056_1168c214` | CANCELLED | — |
| bigu ep01 | `job_1798318896555796715_d5799140` | CANCELLED | — |
| jakepaul ep03 | `job_1798319399336099470_f937de2d` | CANCELLED | — |
| lilbaby ep01 | `job_1798320744491714036_cbf08c9e` | SUCCEEDED | — |
| lilbaby ep02 | `job_1798320746445943431_8fc0b028` | SUCCEEDED | — |
| lilbaby ep03 | `job_1798320748132499036_5b74402a` | FAILED | [TR-04](TR-04.md) |
| mayweather ep02 | `job_1798320749869660179_aae0ccdc` | SUCCEEDED | — |
| mayweather ep03 | `job_1798320751571919391_b7abcab7` | SUCCEEDED | — |
| jakepaul ep01 | `job_1798320753260010426_848f38e7` | SUCCEEDED | — |
| bigu ep01 | `job_1798320754889034473_a684203b` | SUCCEEDED | — |
| jakepaul ep03 | `job_1798320756601738434_945c36e7` | CANCELLED | — |
| wack100 ep02 | `job_1798321841903404020_8790bcb8` | CANCELLED | — |
| mayweather ep01 | `job_1798321880585559669_4f3aa1fa` | CANCELLED | — |
| wack100 ep03 | `job_1798322346863715144_0944bb55` | SUCCEEDED | — |
| jakepaul ep02 | `job_1798324156014301375_b0eacb7f` | CANCELLED | — |
| lilbaby ep03 | `job_1798332533497234276_071fe5b7` | FAILED | [TR-04](TR-04.md) |
| jakepaul ep03 | `job_1798338567443333712_21ec0142` | SUCCEEDED | — |
| wack100 ep02 | `job_1798340945135590003_a299c858` | SUCCEEDED | — |
| mayweather ep01 | `job_1798340947066969785_84003b8d` | SUCCEEDED | — |
| jakepaul ep02 | `job_1798340948901466239_dd8cea42` | FAILED | [TR-02](TR-02.md) |
| lilbaby ep03 | `job_1798343349285501299_4f3e2abe` | SUCCEEDED | — |
| jakepaul ep02 | `job_1798346450744637788_7b6cf8d8` | SUCCEEDED | — |
