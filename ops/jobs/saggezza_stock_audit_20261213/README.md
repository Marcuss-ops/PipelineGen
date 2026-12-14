# Audit stock `Clips/Saggezza` — 2026-12-13

Radice: `Clips/Saggezza` (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`), 46 sottocartelle.
Script: `audit.sh` (un `bin/admin drive-ls` per cartella) e `subs.sh` (conteggio
dentro le sottocartelle di un gruppo). Output grezzo: `/tmp/saggezza_audit.tsv`.

Stock = file `clip_NNN*.mp4` prodotti da `POST /api/stock-pipeline/run`.
Editoriali = tutte le altre clip (nomi a slug da `POST /api/clips/process`).

## Esito dei sei gruppi stock del 2026-12-11

| Gruppo | Cartella | Contenuto oggi |
|---|---|---|
| Fedez / Ferragni | `1RdI5-zd9KDVsGaiKPfKBRwDAVPAqML0q` | 101 clip editoriali; `20261211-stock` ha solo 2 `metadata*.json`, **0 MP4** |
| Briatore / Gregoraci | `1BdO0lNlU0zp2AhIGLbihs0OeTt90FHII` | `20261211-stock` **vuota**, 0 file |
| Bonolis / Bruganelli | `1YCpjQkr2NK6fVPW2qqxgkOZSD8lLvurs` | **vuota** (168 clip del run sparite) |
| Gerry Scotti | `1VdNvTotwE6QqjzI54IIZSgDWDzXbGHwE` | **vuota** (144 clip del run sparite) |
| Costanzo / De Filippi | `1gTAKwloNIM61bbQuu6wsS_dHGFwf0-eX` | 2 file, **0 clip stock** |
| Berlusconi | `1PcTxyVgtbZXA6yqDkKMx14JsaTQSN3Aq` | `20261211-retry` **vuota**, 0 file |

`ops/jobs/stock_batch_20261211/TIMING.md` registra 876 clip pubblicate
(132/168/168/144/144/120 più i retry). Su Drive non ne resta nessuna: restano le
sottocartelle datate vuote e i JSON di metadata. Causa non determinata in questo
audit: nessun job lanciato oggi ha toccato quelle cartelle, e il piano di
`/api/stock-pipeline/run` rimuove dalla **propria** destinazione solo gli
artefatti fuori dal piano nuovo (`reconcilePublishedDestination`).

## Gli altri gruppi (top level della cartella del gruppo)

| Gruppo | File | di cui stock |
|---|---:|---:|
| De Gennaro | 477 | 0 (11 sottocartelle) |
| Mafia | 142 | 0 |
| Fedez e Chiara Ferragni | 101 | 0 (vedi sopra) |
| Corrado Augias | 99 | 0 |
| Paolux | 88 | 0 |
| Ilary Blasi | 77 | 0 |
| Rossella Izzo | 66 | 0 |
| Gratteri | 62 | 0 (4 sottocartelle) |
| totti_ilary_corona_20261130 | 56 | 0 |
| Salvo Riina | 23 | 0 |
| Sonia Bruganelli | 20 | 19 |
| Christian Vieri ed Elisabetta Canalis | 17 | 16 |
| Mara Venier | 17 | 16 |
| Raoul Bova e Rocío Muñoz Morales | 17 | 16 |
| Milano | 17 | 0 |
| Clerici | 16 | 15 |
| Galimbe | 15 | 0 |
| Kaufman | 9 | 0 |
| Maurizio Costanzo e Maria De Filippi | 2 | 0 |
| Garlasco / Vannacci | 1 | 0 (contenuto nelle sottocartelle) |
| Albano Romina Power | 0 | 0 (13 sottocartelle per video) |
| Belén e Stefano | 0 | 0 (2 sottocartelle) |
| Gerry Scotti | 0 | 0 (ricostruito oggi, vedi `../gerry_scotti_stock_20261213/`) |
| Bonolis e Bruganelli, Briatore e Gregoraci, Berlusconi | 0 | 0 (ricostruiti oggi) |
| Celentano e Mori, Tomba e Colombari, Morata e Campello, Cecilia Rodríguez, Damiano David, Elodie e Marracash, Eros e Hunziker, Corona e Nina Moric, Fiorello e Falchi, Briatore e Naomi Campbell, Totti e Ilary Blasi, Vianello e Mondaini, Simona Ventura | 0 | 0 (cartelle vuote) |

I gruppi con 15–19 clip stock al top level (Clerici, Vieri, Mara Venier, Bono,
Bova, Sonia Bruganelli) sono stock piccoli, non i run del 2026-12-11.
