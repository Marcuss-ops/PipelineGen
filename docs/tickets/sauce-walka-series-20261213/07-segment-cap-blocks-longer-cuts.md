# 07 — Il tetto di 50 segmenti blocca l'allungamento del video

## Cosa è successo

I video 2 e 3 della serie sono usciti sotto i 35 minuti richiesti:

- `job_1797186990916351334_c6ec131e` (snitched-on-himself `-v3`) → 33.40 min;
- `job_1797189057882803918_4a0c0c68` (raid-traphouse `-v4`) → 33.00 min.

Il payload usava già 50 segmenti (4 clip intro + 4 commenti + 14 capitoli +
14 clip + 14 epiloghi). Il modo naturale di allungare è aggiungere capitoli:
2 capitoli in più danno 2 clip lunghe e 320 parole.

Ho costruito la variante `-v5` con 16 capitoli (56 segmenti). Il linter la
rifiuta subito:

```
payloadlint: FAIL — 2 of 20 envelope(s)
- .../sauce-walka-raid-traphouse-life-20261213-v5.generate.json: generation:
  plan invalid: code=TOO_MANY_SEGMENTS
  message=script_params.segments has too many entries (max 50)
```

## Perché è un problema

- Il modello scrive circa l'89% delle parole del target, quindi il tempo di
  parola è una leva debole: per +2 minuti di narrazione servirebbero target
  molto alti, che hanno già fatto fallire i run precedenti (ticket 03).
- Con il tetto a 50 segmenti l'unica leva sicura è la durata delle clip.
  Quando le clip lunghe del pool finiscono (qui: nessuna clip libera ≥ 40 s
  rimasta), l'unica strada è riusare clip lunghe di un altro episodio.

## Come l'ho aggirato

Ho tenuto 50 segmenti e ho sostituito le clip corte con clip lunghe già usate
dagli episodi 1 e 2 (`js_daQ-3SxY_2319_2375`, `js_daQ-3SxY_2920_2971`,
`4C6p1AY95yg_1357_1415`, `4C6p1AY95yg_376_471`, `js_daQ-3SxY_3034_3090`,
`4C6p1AY95yg_712_775`, `4C6p1AY95yg_480_535`, `js_daQ-3SxY_0_54`). Durata
delle clip: da 12.8 a 15.8 min (ep. 3) e da 12.4 a 14.7 min (ep. 4). Risultato
misurato: 36.35 min e 35.33 min.

## Fix proposto

Alzare il tetto per la lane longform, oppure aggiungere un tipo di segmento
"clip-only" che non consumi uno slot di narrazione. In alternativa, esporre
nel payload un `min_duration_ms` e lasciare che il planner aggiunga clip fino
a raggiungerlo.
