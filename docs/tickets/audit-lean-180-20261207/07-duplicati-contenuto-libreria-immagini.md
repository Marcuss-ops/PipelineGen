# 07 — 482 file Drive ridondanti: lo stesso SHA-256 archiviato più volte nella libreria immagini

**Data:** 2026-12-07 (UTC)
**Priorità:** P3 — quota Drive, upload e spazio, non latenza di run
**Area:** ingest immagini `source=internet_images` (percorso legacy) vs dedup
per content address del finalizer VidRush
(`internal/app/modules/vidrush/vidrush_materialization.go`,
`reusePublishedImageByContent`)
**Spreco:** Trasporto + Inventario
**Stato:** APERTO — misura eseguita; il dedup esiste solo su un percorso
**Impatto misurato:** 325 gruppi di immagini con lo stesso `content_sha256`;
807 righe; **482 file Drive ridondanti** (807 file distinti per 325 contenuti).

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Trasporto + Inventario |
| Frequenza | 325 gruppi, 807 righe, 482 file Drive ridondanti |
| Tempo cumulato | nessuna singola attesa; upload/archivio duplicato per ogni copia |
| Impatto critical path | indiretto: 807 vettori per 325 contenuti riducono la varietà dei candidati |
| Eliminabile completamente? | sì: stessa identità di contenuto, stesso SHA-256 |
| Riutilizzabile? | sì: una riga + provenance per entità |
| Parallelizzabile? | sì, backfill in batch |
| Dipendenze | committer, `media_asset_sources`, archivio Drive |
| Sforzo | M/L (fusione + rimozione file Drive verificata) |
| Risparmio atteso | −482 file Drive e −482 vettori duplicati |

## Sintomo

Nella libreria immagini ci sono più asset con lo stesso hash SHA-256, ognuno con
la **propria** location Drive (807 `external_id` distinti su 807 righe). Il caso
peggiore osservato: 9 righe per lo stesso contenuto, tutte `source=internet_images`,
`title` vuoto, `index_state=INDEXED`.

## Evidenza misurata

```sql
-- PostgreSQL pipelinegen_media
select count(*) dup_groups, sum(n) rows_in_dups, sum(n-1) redundant
  from (select content_sha256, count(*) n
          from media_assets
         where media_type='image' and content_sha256<>''
           and lifecycle_state <> 'DELETED'
         group by 1 having count(*)>1) d;
-- 325 | 807 | 482

-- ogni riga ha un file Drive diverso
select count(distinct l.external_id) from asset_locations l
  join (…i 807 asset…) x on x.id=l.asset_id where l.location_kind='drive';
-- 807
```

Le 482 righe ridondanti sono il 3,6% delle 13.256 immagini vive.

## Causa radice

1. **Il dedup per content address è locale al percorso VidRush.** Il finalizer
   VidRush cerca `reusePublishedImageByContent` prima di pubblicare; il percorso
   legacy che ha creato queste righe (`source=internet_images`) usa un id
   derivato dal nome/URL, non dal contenuto. Stesso byte, id diverso, nuova riga
   e nuovo upload Drive.
2. **Nessun vincolo globale.** Non esiste un indice unique su
   `(content_sha256, media_type)` per gli asset immagine, né un gate che
   confronti la nuova riga con una esistente prima dell'upload.
3. **Il caso peggiore ha `title` vuoto**: quegli asset non sono riconoscibili
   dalla ricerca testuale e non hanno un soggetto canonico, quindi il dedup per
   identità non li trova mai.

## Impatto

- **Drive**: 482 file in più con gli stessi byte (quota, upload sincroni passati,
  spazio).
- **Voiceover-stage upload**: ogni run che ricrea l'immagine ripete l'upload; il
  nuovo archivio asincrono riduce il costo, ma se il dedup non scatta prima
  dell'evento, il file viene comunque creato.
- **Ricerca**: 807 vettori per 325 contenuti: l'ANN restituisce lo stesso volto
  più volte, riducendo la varietà dei candidati.

## Soluzione

1. **Dedup globale per content address nel committer**: prima di un
   `INSERT`, se esiste un asset immagine con lo stesso `content_sha256` e
   lifecycle vivo, **aggiungere una provenance** (`media_asset_sources` /
   relazione entità-immagine) invece di una nuova riga + nuovo upload.
2. **Backfill**: fondere i 325 gruppi: tenere la riga più vecchia indicizzata,
   spostare le provenance, marcare le altre `DELETED` e rimuovere i file Drive
   ridondanti solo dopo verifica che nessun manifest li referenzi.
3. **Invariante**: query/gate che fallisce se compaiono nuovi duplicati per
   `content_sha256` su `media_type='image'`.
4. **Titolo minimo**: il percorso `internet_images` deve scrivere almeno
   query/URL come `title`/`search_text` (si sovrappone al ticket 04).

## Criteri di accettazione

- Nuovi asset immagine: `count(distinct content_sha256) = count(*)` per una
  finestra di 24 h.
- Dopo il backfill: 0 gruppi duplicati tra asset vivi.
- Nessuna regressione sulla ricerca: un'entità con 9 duplicati restituisce
  ancora l'immagine, una sola volta per contenuto.

## Verifica

```sql
select count(*) from (
  select content_sha256 from media_assets
   where media_type='image' and content_sha256<>''
     and lifecycle_state <> 'DELETED'
   group by 1 having count(*)>1) d;
-- atteso: 0
```

## Rischi

- Due righe possono avere provenienze legittime diverse (due entità, due run):
  la fusione deve preservare la relazione, non solo cancellare.
- La rimozione dei file Drive va dopo il backfill e con una verifica dei
  manifest: irreversible.

## Stato

APERTO — non eseguito in questa sessione. Il backfill dei 325 gruppi richiede
una fusione delle provenance e la cancellazione **irreversibile** di 482 file
Drive solo dopo la verifica dei manifest: è una decisione operativa, non un fix
di codice. Il dedup globale nel committer va progettato insieme al vincolo
`(content_sha256, media_type)`, che oggi non esiste.
