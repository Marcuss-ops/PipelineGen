# Scarpinato vs Meloni — batch clip 2026-12-23

## Esito

**8/8 job SUCCEEDED, 78/78 segmenti verificati (0 issues)** con
`clips_verify.py --drive --inventory-scope batch_subset` (search=unique=ready=expected=drive,
inventory matched=expected per ogni video).

Tema: lo scontro al Senato del 10/12/2026 tra Giorgia Meloni e Roberto Scarpinato
(stragi del '92, "Sciacquatevi la bocca", caso Delmastro, mafia appalti, relazione Antimafia).

## Discovery

`youtube_search_videos.py --query "Scarpinato contro Meloni" --lang it --sort date --exclude-known`
→ 40 risultati nuovi; scartati gli short (<120s) e i duplicati della stessa rissa;
selezionati 8 video (data range 11–17/12/2026) su canali diversi, nessuno già usato
nel manifest `saggezza_scarpinato_20261217` (13 video) né nel catalogo.

| Video | Canale | Durata | Clip | Hook | Micro |
|---|---|---|---|---|---|
| ornO_9CCOyQ — La mossa per non parlare del caso Delmastro? | Roberto Saviano Official | 2180s | 8 | 2 | 2 |
| ebL8tsHngBc — Meloni perde la testa (diretta Scanzi) | Il Fatto Quotidiano | 1794s | 8 | 2 | 2 |
| Lz4nu4WyfN8 — La relazione di maggioranza ribalta la verità | MoVimento 5 Stelle | 1338s | 8 | 2 | 2 |
| vmK9oX8-bNQ — «Sciacquatevi la bocca» | SEGRETI IN POLITICA | 1079s | 8 | 2 | 2 |
| VeS1wetnOpc — «Vi dovete VERGOGNARE». Chi ha ragione? | Serdar Spiega | 1029s | 8 | 2 | 2 |
| 0RpWxCbviY8 — Rissa in Senato sulle stragi del '92 | Casini A Palazzo | 686s | 4 | 1 | 1 |
| m0_S82J9Z3E — Scanzi a VALANGA a Otto e mezzo | Andrea Scanzi | 581s | 4 | 1 | 1 |
| -QTcSC8gxtE — Scarpinato: «A Catania manifestò per Ciavardini» | Il Fatto Quotidiano | 482s | 4 | 1 | 1 |
| **Totale** | | | **52** | **13** | **13** |

## Contenuto delle selezioni (blocchi logici/impatto, tutti ≤40s)

- **Il fatto in aula**: la frase di Meloni ("avete difeso un senatore che ha tentato di
  depistare… non avete l'autorevolezza morale"), "Sciacquatevi la bocca… fascisti!",
  Licheri accompagnato fuori, Pirondini ("squadrismo"), Meloni che chiude la replica.
- **Il merito giudiziario**: il decreto del GIP Santi di Caltanissetta ("attività
  depistante" scritta ma in un'archiviazione contro ignoti, giudizio rimesso alla
  politica), le intercettazioni Natoli-Ingroia non trasmesse, le tre archiviazioni distinte.
- **La primary source M5S**: Scarpinato sulla relazione di maggioranza (citato 286 volte,
  più di Riina), la trattativa Mori-Ciancimino-Riina, Agnese Borsellino e Subranni,
  Contrada/SISDE, l'informativa De Gennaro del 1994.
- **Le letture dei commentatori**: Saviano (Delmastro come vero movente), Scanzi
  ("il padre dei nervi scoperti"), Fatto Quotidiano, Serdar (fact-check bilanciato),
  Casini A Palazzo (ricostruzione con costi del Senato), Segreti in Politica
  (intervento integrale di Bevilacqua: Trump/Le Pen, Gaza, dazi, riarmo).

## Regole applicate (richieste esplicite utente)

- Max 40 s per segmento (clip 23–40s, hook ≤15s, micro ≤10s), finestre agganciate alle cue.
- Vector_description ≥30 parole (30–170), template "In questo video del canale YouTube
  <canale> («titolo»), dedicato a Roberto Scarpinato…" + frase reale della trascrizione +
  persone nominate; `source_channel` dedicato nel payload.
- Indicizzazione al commit (enrich prima del builder), ricevute copyright.v1,
  assembly_ready misurata, cartelle `20261223-clips-<id> - <titolo>` sotto
  `Clips/Saggezza/Roberto Scarpinato` (`1x42uafyiZvK2eC8eRNS8AkFoLJj6yMUQ`).

## Note di pipeline

- Override copertura registrato solo per i bucket da 10 min su `vmK9oX8-bNQ` (1079s) e
  `VeS1wetnOpc` (1029s): `ceil(durata/600)=2 < min_buckets=3`, matematicamente impossibile;
  conteggi clip/hook/micro tutti soddisfatti legittimamente.
- Fix editorial `Lz4nu4WyfN8`: hook finale snappato oltre la durata sorgente (1339s > 1338s),
  ristretto a 22:11–22:17 e rebuilt.
- Le trascrizioni auto-caption YouTube cadono a fine video: verificare sempre l'ultima
  finestra contro la durata reale.

## Comandi

```bash
./scripts/with-velox-auth python3 ops/tools/youtube_search_videos.py --query "Scarpinato contro Meloni" --lang it --sort date --limit 40 --exclude-known --group scarpinato --folder-id 1x42uafyiZvK2eC8eRNS8AkFoLJj6yMUQ --out ops/jobs/scarpinato_meloni_20261223/sources.json
./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py --job-dir ops/jobs/scarpinato_meloni_20261223
python3 ops/jobs/scarpinato_meloni_20261223/make_editorial.py
python3 ops/tools/clips_enrich_editorial.py --job-dir ops/jobs/scarpinato_meloni_20261223 --min-words 30
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/scarpinato_meloni_20261223 --validate-job
./scripts/with-velox-auth python3 ops/tools/clips_submit.py --job-dir ops/jobs/scarpinato_meloni_20261223 --apply
./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/scarpinato_meloni_20261223 --drive --output-json verify-result.json --inventory-scope batch_subset
```
