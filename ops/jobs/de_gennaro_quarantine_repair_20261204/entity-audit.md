# Audit entità ASR nel corpus De Gennaro

**Data:** 2026-12-04
**Database:** `pipelinegen_media` (Postgres, container `pipelinegen-postgres-test`)
**Perimetro:** 23 sorgenti YouTube del corpus De Gennaro (14 del conteggio
CLIP-LOCATIONS + `Qjvt`, `h3DQ`, `kIno`, `pR91`, `THU`, `hgLY` + le 3 fonti del
ponte 2026-12-04)
**Stato:** COMPLETATO — sola lettura, nessuna scrittura

## Metodo

Per ogni asset del perimetro sono stati letti `metadata_json`
(`mentioned_people`, `speakers`, `title`, `summary`, `topics`) e la traccia
`it` originale corrente. Ogni entità è stata classificata con tre controlli:

1. presenza letterale nel transcript corrente;
2. presenza parziale (token del nome, ≥ 60%);
3. similarità fuzzy (ratio ≥ 0,80) contro una lista di nomi canonici del caso.

Il terzo controllo è indispensabile: il metadata builder copia i nomi dal
transcript, quindi un nome sbagliato **nel transcript** produce un'entità
sbagliata che il controllo 1 considera "presente".

## Numeri

| | |
|---|---|
| asset nel perimetro | 368 |
| con transcript originale corrente | 320 |
| entità distinte in `mentioned_people` | 230 |
| occorrenze totali | 395 |
| etichette `speakers` distinte | 74 |
| varianti ASR di nomi canonici | **23** (34 asset) |
| entità in metadata assenti dal transcript | **2** |

## 1. Entità in metadata che non esistono nel transcript

Sono le uniche due non giustificate nemmeno dal testo ASR:

| asset | entità | forma ASR nel transcript | corretta |
|---|---|---|---|
| `yt_3By8Vxp5VXM_1419_1582_v1` | `Salvatore Borsigino` | `Salvatore Borsignino` | **Salvatore Borsellino** |
| `yt_3By8Vxp5VXM_1593_1808_v1` | `Salvatore Borsignola` | `Savatore Borsignola` / `Borsignoli` | **Salvatore Borsellino** |

Entrambe le clip parlano di Salvatore Borsellino, fratello di Paolo. Il
metadata ha introdotto una terza grafia diversa da quella del transcript.

## 2. Varianti ASR copiate dal transcript

Sono nomi sbagliati nel transcript e quindi nel metadata. Non sono invenzioni
del metadata builder, ma restano entità false nell'indice.

| canonico | varianti | asset |
|---|---|---|
| Gianni De Gennaro | `Gianni De Genaro`, `Gianni de Giannaro`, `Gianni De Gea`, `De Genaro`, `Di Gennaro`, `Deggennaro`, `Decennaro`, `Veggennaro`, `Gennaro` | 14 |
| Michele Greco | `Michela Greco`, `Michele Grieco` | 3 |
| Salvatore Borsellino | `Borsellini`, `Salvatore Borsigino`, `Salvatore Borsignola` | 3 |
| Bernardo Provenzano | `Benardo Provenzano`, `Rine Provenzano` | 2 |
| Arnaldo La Barbera | `Arnald La Barbera`, `Hernando La Barbera` | 2 |
| Salvatore Contorno | `Tottuccio Contorno`, `Salvadori Contorno` | 5 |
| Tommaso Buscetta | `Tommaso Buscetti` | 1 |
| Salvatore Riina | `Rina` | 2 |
| Stefano Bontate | `Bontà` | 4 |

`Gennaro` da solo e `Tottuccio` sono varianti accettabili (cognome nudo,
grafia del soprannome); le altre sono errori di riconoscimento. `Bontà` è
corretto solo quando il contesto è l'omicidio Bontate: nel corpus ricorre
anche come parola comune.

L'elenco completo con gli asset è in `entity-audit-variants.csv`.

## 3. Speakers

Nessun nome proprio falso. Le 74 etichette sono ruoli generici
(`primary speaker`, `narrator`, `commentator`, `analyst`, `witness`,
`reporter`, `conversationalist 1/2`, …) oppure nomi già presenti nel
transcript (`Peruzzi`, `De Gennaro`).

## Falsi positivi esclusi

| entità | perché non è un errore |
|---|---|
| `Giuseppe Mandala` | persona reale: `Giuseppe Mandalà`, pensionato parente di Contorno, citato nel transcript |
| `Mario Monti` | riferimento politico reale, non un errore per `Mario Mori` |
| `Contate` | rumore ASR, non una variante di `Bontate` |
| `Attilio Bolzoni` | giornalista reale, voce del video `Jt2DzyqVTw0`: non pronuncia il proprio nome |
| `General Pollari` | il transcript dice `generale Pollari`; il match fallisce solo per la lingua |

## Conseguenza operativa

Correggere `mentioned_people` non basta a togliere il nome sbagliato
dall'indice: il transcript stesso contiene la forma errata e il rebuilder la
include in `search_text`. Due strade:

1. **correzione editoriale** della traccia `it` (nome giusto nel testo), poi
   `make rebuild-search-text ASSET_IDS=… APPLY=1`;
2. **normalizzazione dei nomi** nel metadata builder (mappa
   variante → canonico) prima della scrittura, così le clip future non
   ereditano l'errore.

La prima è l'unica che pulisce anche l'embedding delle clip già indicizzate.
