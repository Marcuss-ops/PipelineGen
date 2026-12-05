# Trilogia: epilogo a target 150 rifiutato sotto il minimo 100

**Status:** RESOLVED — minimo abbassato a 80, target 150 conservato; V1/V2 pubblicati
**Priority:** P1
**Area:** Script generation / epilogue validation / small model
**Observed:** 2026-12-04T19:28Z
**Job:** `job_1796411974207760229_9e2f887d` (V2)

## Errore

Il job V2, inviato con epilogo `target_words: 150`, `min_words: 100`,
`max_words: 200`, è fallito in `GENERATING_SCENE_TEXT` dopo 8m44s:

```text
scenetext: segment 48 generate failed:
segment[0] did not produce one valid paragraph
(target=150 words, minimum=100, requested_minimum=100, maximum=200;
 reasons=segment[0] words=89 below effective minimum=100
 (requested_minimum=100 target=150);
 total words=89 below minimum=100 target=150)
```

Il modello (`gemma4:e4b`) ha prodotto 89 parole: sopra il vecchio minimo 80,
sotto il nuovo minimo 100. La validazione ha quindi scartato l'unico paragrafo
e l'intero stage è fallito.

Nello stesso giro V1 (`job_1796411968558849177_aea3a68d`) ha completato il testo
con lo stesso target: il limite è sensibile al singolo segmento, non
deterministico per tutti i video.

## Contesto

Per portare i tre montaggi sopra i 35 minuti (erano 34:08, 34:52 e 31:57) sono
stati alzati i target dell'epilogo: 120 → 150 parole per V1/V2 e 180 → 220 per
V3 (V3 ha il ceiling 220 del payloadlint). Insieme al target è stato alzato il
minimo da 80 a 100, ed è quello che ha reso il job fragile: la coda lunga del
modello produce 85–95 parole su alcune parti.

Due giri precedenti (V1-v7, V2-v7) erano caduti con `no segments generated`
mentre V3 stava generando in parallelo: sintomo diverso (risposta vuota), molto
probabilmente contesa sul modello, non il minimo dell'epilogo.

## Correzione

- `build_trilogy.py`: epilogo V1/V2 `(150, 80, 200)` — target 150 conservato per
  la durata, minimo riportato a 80 come nella configurazione che aveva già
  prodotto consegne valide (ticket 23–25, 40).
- V3 resta `(220, 130, 270)` perché il suo payload è già andato a buon fine con
  quel minimo (job `job_1796411165880532388_8706a69b`).
- Le micro-descrizioni tornano a 25 parole (V3: 35) dopo che il target 30 aveva
  coinciso con risposte vuote del modello su V1/V2.

## Esito

- V1 `job_1796411968558849177_aea3a68d`: SUCCEEDED, 36:39.
- V2 `job_1796412624023136280_cf48e287`: SUCCEEDED, 35:29.
- V3 `job_1796411165880532388_8706a69b`: SUCCEEDED, 36:05.

Tutti e tre dentro la forbice 35–50 minuti e pubblicati nella cartella
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`.

## Follow-up Saviano — 2026-12-04

Il job `job_1796416392025426393_5e7290f1` (Saviano, 36:02) ha prodotto 18
parti da 83–109 parole (media 94,3; totale 1.697) con target 150 e minimo 80:
il minimo ha retto, il target no. La forbice 35–50 è rispettata. Dettagli e
opzioni in ticket 51. Conferma che il target 150 è una spinta editoriale, non
un vincolo di validazione; se diventa vincolante serve un repair loop o un
modello più grande.

## Nota per il futuro

Il minimo di un segmento non dovrebbe essere alzato insieme al target senza
misurare la distribuzione reale delle risposte: il modello piccolo produce
code di 10–20 parole sotto il target. La validazione deve restare permissiva
sul minimo e usare il target solo come spinta editoriale.
