# pipelinegen-muscles: decode loudness cold riportato come cache hit

**Stato:** CLOSED
**Priorità:** P1
**Rilevato:** 2026-11-30

## Evidenza

`TestRenderAudioPlanReportsPreMixTimingsAndCachesLoudness` fallisce prima del
secondo render: il worker misura la loudness del BGM, ma il campo intero
`loudness_ms` resta zero. Il test fallisce in modo ripetibile anche con un
binario costruito dalla sorgente corrente.

## Causa e correzione

Il worker convertiva il wall time con `Duration::as_millis()`, che tronca a zero
un decode completato in meno di un millisecondo. Il worker ora riporta almeno
1 ms quando esegue un decode cold; una cache hit continua a riportare 0.

È stato inoltre esteso `build-semantic-engine.sh` affinché costruisca e verifichi
insieme `semantic-engine` e `pipelinegen-muscles`. In precedenza il worktree
pulito aggiornava il primo lasciando il binario muscles installato da una
release vecchia.

## Verifica

Il test isolato passa tre volte consecutive con
`BrainRust/target/release/pipelinegen-muscles` SHA-256
`6e6797de0b0e170f831627acf6420cd70313a413a3ec47bb6b5158d16e953762`.

Il rebuild pulito da `BrainRust@96de81c` ha installato semantic-engine
(`279cc39279af90dd4d6c0e3fff3cd62b886d98e4a62d841d5eeac5418b73d61b`) e
pipelinegen-muscles (`7b775f4acd1297679eca021e4dc786fe0b71240aa968fcc484fc592403477205`).
`go test ./internal/platform/media/rustexec -count=1` passa in 194,155 ms; il
test loudness isolato passa tre volte consecutive.
