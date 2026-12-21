# Job lil_durk_trapologist_20261220 — clip dalle interviste originali usate da Trapologist

Data: 2026-12-20 · Destinazione Drive: `Clips/Rap/Lil Durk` = `1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL` (creata dentro Rap A)

## Fonti (7 video — le interviste originali dietro la compilation "When Lil Durk Had 0 Tolerance For Disrespect")
- `nUsElRY2rYk` — The Game on Past Beef with Lil Durk (VladTV, Part 31)
- `s9t4GPW1CFg` — Lil Durk Explains How the Tyga Beef Began (VladTV 2014)
- `xZ1e-lF1ttg` — Lil Durk on Beef with Game & Tyga, Nunu Killed After Signing to OTF (VladTV 2014, extended)
- `afQKtTm6yGc` — FBG Cash Claims Lil Durk Told Him to take a Photo at King Von's Mural (No Jumper Clips)
- `kbEsGCbQGhM` — FBG Cash on Lil Durk Beef / Pic at King Von's Mural (Cam Capone News)
- `b92PfcokiYI` — Lil Durk su Off The Record w/ DJ Akademiks (3h29m, Gunna "rat" + Quando Rondo)
- `Szqm7V1Muwc` — THE DOWNLOAD: JUSTIN LABOY + YE (Kanye sulla barra Yeezy)

## Pipeline
1. Durate via yt-dlp; 2 search di completamento (Akademiks, Laboy)
2. Trascrizioni → **7/7 OK**
3. Editoriale `gen_editorials.py` (boost: durk/tyga/game/yeezy/gunna/rat/quando/rondo/ysl/verse…)
4. Payload → **115 segmenti consegnati** (7/7 job), copyright ON
5. Submit `clips-lildurk-20261220-*`; verify → **ok: true, 7/7, 115 segmenti, 0 issues**

## Incidenti gestiti
- `kbEsGCbQGhM`: 2 finestre (03:49–04:00, 04:03–04:13) fallite con `COPYRIGHT_RECEIPT_AUDIO unavailable_no_audio` → r2 con finestre spostate; le 2 finestre r1 erano comunque finite nel folder → r3 con payload a 14 segmenti per identità verificabile → SUCCEEDED e verify verde.
- `nUsElRY2rYk` (160s): seg 02:37–02:42 oltre EOF → corretto a 02:31–02:38, r2 SUCCEEDED.
- `b92PfcokiYI` (3,5h): coverage gate → override registrato (finestre sparse su longform).

## Note social clip non incluse
Le clip social citate da Trapologist (telefonata Bella Banks, King Yella ad Adriana's, live IG di Perkio) non hanno link diretti nelle fonti fornite: non processate in questo batch.
