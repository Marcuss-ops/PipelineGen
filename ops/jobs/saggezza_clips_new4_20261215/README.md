# Saggezza Clips — 4 video nuovi, 2026-12-15

Video richiesti dall'utente con messaggio "Estrai i momenti salienti...":
`M48QEwyD6gI` (Carminati), `HHf3cejWd4A` (Garlasco),
`6dYg8Pn-Nzw` e `oq9ibO9G370` (Ballando con le Stelle).

Niente stock qui: flusso `/api/clips/process` con copyright
`{"zoom_percent":5,"mirror":true,"old_tv_audio":true}` su tutti i segmenti.
Ogni video ha clip lunghe (max 40 s), hook (max 15 s) e micro clip.
Le scelte editoriali con `topic`, `vector_description`, `summary` sono in
`editorial/` e in `output/` nello schema richiesto dall'utente.

## Cartelle

| Cartella | ID |
|---|---|
| Clips/Saggezza/Carminati/20261215-clips | `15np7pWsPZgpMQ6qXwrR0-NNiBSKZdZx1` |
| Clips/Saggezza/Carminati/20261215-clips-M48QEwyD6gI | creata dal job |
| Clips/Garlasco/20261215-clips-HHf3cejWd4A | `1qDwFlqZz0vzNrQFPXNCXfO3iEALiBVw4` |
| Clips/Francesco Totti e Ilary Blasi/Noemi Bocchi | `1mU0xdAYooKBsQCqYFPDbWIUQcU8gPeZy` (creata oggi) |
| .../Noemi Bocchi/Ballando sotto le stelle | `1N15ZimjGnl2jKnmuyhxrcy_XflDRwtyV` (creata oggi) |

La macro `Francesco Totti e Ilary Blasi` esisteva già. `Noemi Bocchi`
e `Ballando sotto le stelle` non esistevano: create oggi come chiesto.
I due video Ballando sono andati in `Ballando sotto le stelle`.

## Esito (verificato su Drive)

| Video | Segmenti richiesti | File su Drive |
|---|---:|---:|
| M48QEwyD6gI Carminati | 8 | 8 |
| HHf3cejWd4A Garlasco | 9 | 9 |
| 6dYg8Pn-Nzw Ballando | 12 | 12 |
| oq9ibO9G370 Bocchi | 12 | 12 |

Job: `job_1797321095386732231_b20e00bf` OK, `job_1797321095463442013_44f8d186` OK,
`job_1797321095534939111_658b7c73` FAILED parziale (7/8, hook pistola),
`job_1797321095605299626_9a9986f4` FAILED parziale (6/9 poi 8/9).
Recuperi: Carminati fix `job_1797321565715566810_88a64b04` OK;
Garlasco clip 5 con fine 01:36 oltre la durata video (94 s) ->
`ffprobe_validation_failed expected 24.0s got 22.0s`, rifatto con
fine 01:33 `job_1797321751838889143_b99d5ed0` OK (file
`yt_HHf3cejWd4A_72_93...`, 21 s).
