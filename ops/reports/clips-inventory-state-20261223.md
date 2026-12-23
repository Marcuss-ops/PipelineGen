# Stato dell'albero Clips — inventario completo (2026-12-23)

Domanda: "quante clip abbiamo per soggetto, per tutte le cartelle dentro `Clips`?"
Risposta completa in `ops/reports/clips-fleet-count-20261223.md` (tabella di 267 soggetti).
Questo file è la lettura d'insieme e i residui.

## Numeri

| | |
|---|---:|
| radice `Clips` | `1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD` |
| soggetti (cartelle `Categoria/Soggetto`) | **267** |
| clip in catalogo | **13.468** |
| video sorgente distinti | **1.328** |
| cartelle foglia | **1.103** |
| indicizzate (INDEXED) | **13.423** (99,7%) |
| file `.mp4` su Drive | **15.515** |
| soggetti allineati (catalogo = indicizzate = Drive) | **218/267** |

Comando (una passata, non uno per soggetto):

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_fleet_count.py \
  --json-out /var/tmp/clipsfleet/fleet.json \
  --markdown-out ops/reports/clips-fleet-count-20261223.md
```

Tempi reali misurati: **~6 min** a freddo (catalogo 30 s, inventario indicizzati 2 min 20 s,
listing Drive 4 min su 12 categorie in parallelo), **~30 s** con le cache
(`--indexed-file`, `--drive-ls-file`).

## Cosa è stato corretto in questo giro

1. **Backfill `folder_id` / `folder_path`** su tutte le clip YouTube:
   `matched=14129 updated=13147` (radice `Clips`, non la stock di default).
2. **Edge gerarchia** rinnovati dopo il backfill: `catalog_leaves=2770 edges=2904`.
3. **282 `folder_path` stantii** (batch `20261220-clips-*` e `20261221-clips-*`: mancava la
   categoria, es. `20261220-clips-6LvK5TYFc84` invece di
   `Rap/Lil Baby/20261220-clips-6LvK5TYFc84`): riparati con
   `bin/admin folder-path-backfill --asset-ids … --folder-path …`, 17 gruppi / 240 asset, 0 errori.
4. **`drive-ls` tronca a 5 minuti** (timeout fisso nel comando): una scansione unica di
   `Clips` salta intere categorie (`Rap`). Il conteggio fleet elenca quindi **per categoria**
   (12 chiamate in parallelo) e unisce i risultati.

## Residui noti (non sono conteggi sbagliati: sono dati mancanti o di scarto)

### 2.314 file `.mp4` su Drive senza riga in catalogo (46 soggetti)

Clip depositate su Drive da pipeline precedenti e mai entrate in catalogo: non sono
ricercabili né indicizzate. Le più grosse:

| soggetto | in catalogo | su Drive | in più |
|---|---:|---:|---:|
| Saggezza/Gigi D'Alessio e Anna Tatangelo | 27 | 474 | +447 |
| Saggezza/Flavio Briatore e Elisabetta Gregoraci | 89 | 257 | +168 |
| Saggezza/Paolo Bonolis e Sonia Bruganelli | 100 | 268 | +168 |
| Saggezza/De Gennaro | 575 | 736 | +161 |
| Saggezza/Maurizio Costanzo e Maria De Filippi | 101 | 245 | +144 |
| Saggezza/Fedez e Chiara Ferragni | 182 | 314 | +132 |
| Saggezza/Vannacci | 0 | 93 | +93 |
| Saggezza/Silvio Berlusconi | 94 | 238 | +144 |

Verificato su un campione (Vannacci): gli asset ID non esistono né in catalogo né
nell'inventario indicizzato. Sono file orfani. Da decidere: ingerirli (onboarding) o
archiviarli.

### 267 clip in catalogo senza `.mp4` nella cartella Drive

- **221 clip `Rap/Lil Baby`** (batch 20261220): il file Drive è **in trash**
  (`trashed: true`), la riga a catalogo è ACTIVE/INDEXED con copia locale. O si ripristina
  il file su Drive o si ritira la riga.
- **42 asset "(senza cartella)"** e **4 "Mike Tyson canonical replacement clips"**:
  asset con id Drive nudo (non `yt_…`), fuori dall'albero `Clips` (canonical replacement).

### 45 clip in catalogo non indicizzate

Le stesse 42 righe "senza cartella" (id Drive nudi, `cliprender_*`) più 3 in
`Rap/Sauca Walka` (`qa-20261209`). Non sono clip editoriali YouTube.

## Regola

Per un soggetto singolo: `ops/tools/clips_subject_count.py --folder-id <radice> --name`.
Per tutto l'albero: `ops/tools/clips_fleet_count.py`. Entrambi escono 0 solo se
catalogo, indice e Drive concordano.
