# Inventario Drive e copertura persone/interviste — 2026-12-23

**Fonte:** `GET /api/drive/files?folder_id=…` (nomi cartelle) + `velox clips inspect-folder <id> --recursive --json` (conteggio asset) + incrocio con i file `editorial/*.json` dei batch che hanno scritto in quelle cartelle. Nessun file MP4 aperto; i conteggi “intervista” sono basati sui termini presenti nei metadata editoriali, non su visione.

## Stato oggi

| Root Drive | ID | Cartelle | Asset | Ready | Unmeasured | Cartelle 20261223 |
|---|---|---:|---:|---:|---:|---:|
| Ballando con le stelle | `10AyqXm6tJ_orBhsXdg3AF21u-2B-4VE9` | 15 | 123 | 123 | 0 | **0** |
| Garlasco | `1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp` | 85 | 1306 | 1194 | 112 | **0** |

- **Ballando**: 14 cartelle `20261221-clips-…` + 9 clip sciolte nella root (`yt_VP0PNnmaYJ8_…`). Nessun contenuto `20261222` o `20261223`.
- **Garlasco**: 1 cartella `20261222-clips-RcxlPOdvvXY…` (40 clip, tutte `ready`) oltre a 64 cartelle `20261221`, 14 `20261219` e altre storiche.
- I payload preparati oggi creeranno le cartelle `20261223-clips-<videoId>` **solo dopo il submit**, che non è stato eseguito.

## Copertura persone (video che le nominano nei metadata)

### Ballando (14 video con editoriale in Drive)

| Persona | Video |
|---|---:|
| Milly Carlucci | 14 |
| Guillermo Mariotto | 10 |
| Noemi Bocchi | 6 |
| Barbara D’Urso | 6 |
| Giovanni Pernice | 5 |
| Rossella Erra | 3 |
| Francesco Totti | 2 |

Solo **1 video** ha “intervista” nei metadata: la copertura è soprattutto servizi/reazioni, non interviste dedicate.

### Garlasco (75 video con editoriale in Drive)

| Persona | Video |
|---|---:|
| Andrea Sempio / Alberto Stasi / Chiara Poggi | 75 (tag ricorrenti) |
| Luciano Garofano | 35 |
| Francesco De Stefano | 21 |
| Lovati | 16 |
| Bocellari | 7 |
| Marco Poggi | 8 |
| Muscio | 8 |
| Denise Albani | 4 |
| Gemelle Cappa | 1 |
| “15mila euro” | **0** |

**9 video** hanno “intervista” nei metadata.

## Gap rispetto ai nuovi payload pronti (non inviati)

| Tema | Nuovi video RAI | Copertura Drive attuale | Giudizio |
|---|---|---:|---|
| Vittoria/percorso Noemi Bocchi | 4 | 6 video | Già coperto ma solo fino al 21/12 |
| Barbara D’Urso | 1 | 6 video | Coperto |
| Totti/retroscena | 1 | 2 video | Coperto, ma poco |
| Finale/backstage | 2 | Mariotto 10, Carlucci 14 | Coperto |
| Lovati contesta intercettazioni | 1 | 16 video | Ben coperto |
| Gemelle Cappa | 1 | 1 video | **Sottocoperto** |
| Caso dei 15mila euro / legali Sempio | 1 | 0 video | **Nuovo, assente** |
| Bocellari | 0 nuovi | 7 video | Coperto |

## Conclusione

- Non mancano i **volti principali**: Noemi, Pernice, Barbara, Totti, Mariotto, Carlucci (Ballando) e Sempio/Stasi/Poggi/Garofano/De Stefano (Garlasco) sono già presenti.
- Mancano soprattutto: **(1)** contenuti del 22–23/12 in Drive (i payload sono pronti ma non inviati), **(2)** interviste dedicate a Ballando, **(3)** il tema “15mila euro” e una copertura più solida delle gemelle Cappa.
- 112 asset Garlasco risultano `unmeasured`: se dovranno essere usati in un render, passare da `assembly_ready=true` o farli misurare prima del preflight.

**Prossimo intervento consigliato:** quando darai il via, inviare i 11 payload pronti; poi valutare una discovery mirata per “Noemi Bocchi intervista”, “Pernice intervista” e “Cappa 15mila euro”.
