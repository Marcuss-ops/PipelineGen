# Clip del primo video senza traccia timed `it` per i sottotitoli

**Status:** SUPERSEDED — causa (sottotitoli su clip senza traccia) corretta nel codice; v2h e trilogia consegnati.
**Priority:** P2
**Area:** Cliprender / materializzazione sottotitoli
**Observed:** 2026-12-04
**Job:** `job_1796386567010008548_da854ac2`
**Run:** `run_ee077ff7-2951-4fcf-9050-cdb1f72f8cc7`
**Payload:** `contorno-arresto-1989-v8.generate.json`, scena `contesto-09`

## Errore

Il job ha completato script e voiceover (50/50 scene riusate) ed è fallito a
`RENDERING_VIDEO`:

```text
localized render reused voiceover scene contesto-09 language it failed:
localized render: materialize requested subtitles "it" on
"yt_pR91fQFxIy8_8_12_v1": texttracks.EnsureTranslatedSubtitleTrack:
"yt_pR91fQFxIy8_8_12_v1" has no timed transcript track for "it"
after materialization
```

## Causa osservata

La clip `yt_pR91fQFxIy8_8_12_v1` è un estratto di 4 secondi dal maxiprocesso
(Canale `Scintille di futuro`, titolo italiano). La traccia disponibile è
etichettata `es`, non `it`. La materializzazione della traduzione fallisce nel
bridge Argos:

```text
translation: primary provider failed, falling back source="es" target="it"
reason="argos: bridge error: argos translate(es->it) failed:
'NoneType' object has no attribute 'translate'"
translation: no provider available for es->it
```

Stessa classe del ticket 14 (secondo video, clip
`yt_pR91fQFxIy8_32_36_v1`). Nei log compaiono anche coppie `hr->it` e `bn->it`
su altre clip, segno che l'attribuzione linguistica automatica delle clip
brevi è inaffidabile. Il preflight non verifica la presenza di una traccia
timed nella lingua dei sottotitoli: il costo viene pagato solo al render.

## Azione

1. Sostituire la clip con una che abbia una traccia timed `it` READY, oppure
   rigenerare la trascrizione forzando la lingua `it` e verificarla prima del
   submit.
2. Non usare `yt_pR91fQFxIy8_8_12_v1` e `yt_pR91fQFxIy8_32_36_v1` finché la
   traccia `it` non è disponibile.
3. Aggiungere un gate di preflight che verifichi, per ogni clip con sottotitoli
   attivi, una traccia timed nella lingua target o una sorgente traducibile.

## Esito

Job `FAILED` in dead letter queue (`retry_count: 0`), nessun video finale.
Il testo e il voiceover restano riutilizzabili; il rilancio con la clip
corretta non deve rigenerare la sceneggiatura.
