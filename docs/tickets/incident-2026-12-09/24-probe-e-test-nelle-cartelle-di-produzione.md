# 24 — Probe e artefatti di test nel catalogo e nelle cartelle di produzione

**Data:** 2026-12-09
**Priorità:** **P2** (igiene: risultati di ricerca e cartelle operatore
inquinati)
**Area:** `clips.process` (`local_only`), catalogo `media_assets`,
cartella Drive `Clips/Rap/Sauca Walka`
**Stato:** **CHIUSO LATO CODICE E DATI** — `probe`/`register=false` sono
onorati e un probe con destinazione Drive viene rifiutato; il probe
`yt_RbqkMSu2Si4_0_5_v1` è stato ritirato con `bin/admin
delete-clip-by-drive-file` (soft-delete) e i 35 file `speedtest`/`mirrorab`
sono stati spostati in `Sauca Walka/_excluded/qa-20261209`. Live:
`source_id=RbqkMSu2Si4` → 40, marker QA nella cartella → 0.

---

## 1. Sintomo

### 1.1 Probe nel catalogo

Il job di prova `local_only` (segmento 0–5 s) ha creato e indicizzato un
asset reale:

```bash
curl -sS "$VELOX_BASE_URL/api/assets/operator/assets/yt_RbqkMSu2Si4_0_5_v1" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{id,lifecycle_state,index_state,has_drive_file,has_local_file}'
```

```json
{
  "id": "yt_RbqkMSu2Si4_0_5_v1",
  "lifecycle_state": "ACTIVE",
  "index_state": "INDEXED",
  "has_drive_file": false,
  "has_local_file": true
}
```

La ricerca per `source_id=RbqkMSu2Si4` restituisce **41** asset invece di
40; il 41° è il probe senza file Drive.

### 1.2 Test nella cartella di produzione

`Clips/Rap/Sauca Walka` (`1s5dNl…`) conteneva **177 file** prima del job
odierno, tra cui:

- `speedtest-20261208-01…08` (più copie dello stesso segmento);
- `mirrorab-*`, `mirrorab-deferred-*`, `mirrorab-warm*`, `mirrorab-cold*`;
- più take dello stesso clip (`yt_JmUgSGAi1I4_500_530_v1` con suffissi
  diversi);
- clip di job precedenti con slug italiani, mescolate ai test.

Questi file sono ricercabili e occupano la cartella che l'operatore usa per
la produzione.

---

## 2. Causa

1. **`local_only` non significa “non registrare”.** Il flag evita solo la
   pubblicazione Drive; l'asset viene comunque committato e indicizzato.
2. **Nessun flag `dry_run`/`register=false`** nel payload `clips.process`.
3. **Nessuna convenzione di naming per i probe.** Il nome
   `probe acquisizione 2` e la categoria `probe` non attivano quarantena o
   esclusione dall'indice.
4. **Nessun TTL/sweeper** per asset senza Drive creati da test.
5. **Upload di artefatti di benchmark nella cartella di produzione** con
   suffissi liberi (`speedtest-…`), senza una cartella QA separata.

---

## 3. Soluzione completa, passo per passo

### Passo 1 — Modalità probe esplicita

Aggiungere a `ExtractRequest`:

```json
{
  "probe": true,
  "register": false,
  "destination": {"folder_id": "...", "create_subfolder": false}
}
```

Semantica:

- `probe=true` → nessuna pubblicazione, nessuna registrazione catalogo,
  nessun evento outbox; il result contiene solo path locali e SHA;
- `register=false` → cut locale ma nessun `media_assets`;
- `local_only=true` resta “nessun Drive, ma asset registrato” (comportamento
  attuale documentato); non usarlo per i test.

In alternativa, usare un endpoint dedicato
`POST /api/clips/probe` che non accetta `destination` né `register`.

### Passo 2 — Quarantena automatica dei probe

Se per compatibilità un probe viene registrato:

- `metadata.probe=true`, `metadata.expires_at=now+24h`;
- `index_state` forzato a `NOT_INDEXABLE` (non deve apparire in search);
- sweeper orario che archivia/elimina gli asset scaduti senza Drive.

### Passo 3 — Pulizia dell'artefatto esistente

Nessuna route HTTP di delete è esposta in questa build; usare il servizio
canonico di deletion (`internal/capabilities/deletion.DeleteAsset`) da CLI o
job amministrativo:

```text
DeleteAsset(ctx, "yt_RbqkMSu2Si4_0_5_v1", permanently=false)
```

Passi:

1. verificare che `has_drive_file=false` e che il path locale sia sotto
   `data/media/clips/`;
2. soft-delete (tombstone) e rimozione dall'indice;
3. verificare che la ricerca `source_id=RbqkMSu2Si4` torni a 40;
4. opzionale: rimuovere il file locale.

Non eseguire `DELETE FROM media_assets` a mano: il soft-delete gestisce
outbox, embedding e locations.

### Passo 4 — Audit delle cartelle di produzione

Script di sola lettura per trovare artefatti di test:

```bash
curl -sS "$VELOX_BASE_URL/api/drive/files?folder_id=1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq -r '.files[].name' \
  | grep -Ei 'speedtest|mirrorab|probe|test|tmp' \
  > qa-artifacts-20261209.txt
```

Poi:

1. creare `_excluded/qa-20261209` sotto la cartella (o sotto la root
   canonica);
2. spostare i file con `POST /api/drive/move` (non cancellare);
3. aggiornare i job/benchmark perché scrivano in una cartella QA dedicata,
   non in `Clips/Rap/<artista>`;
4. verificare che i conteggi di produzione tornino ai soli clip reali.

### Passo 5 — Guardrail

- Rifiutare `destination.folder_id` di produzione quando
  `probe=true` o `category=probe/test` (400
  `PROBE_TO_PRODUCTION_FOLDER`).
- Convenzione nomi: prefisso `_qa/` o `_probe/` per gli artefatti di test.
- Nel job di benchmark, usare un folder ID QA configurabile
  (`VELOX_QA_FOLDER_ID`), mai un folder artista.
- Test: un probe con destination di produzione deve fallire; un probe con
  folder QA non deve creare righe `media_assets`.

---

## 4. Test e verifica

```bash
# dopo la pulizia del probe
curl -sS -X POST "$VELOX_BASE_URL/api/media/search" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"","filters":{"source_id":"RbqkMSu2Si4"},"limit":200}' \
  | jq '{total, has_probe:([.items[].asset_id]|index("yt_RbqkMSu2Si4_0_5_v1")!=null)}'
# atteso: total=40, has_probe=false

# la cartella produzione non contiene marker QA
curl -sS "$VELOX_BASE_URL/api/drive/files?folder_id=1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq -r '.files[].name' | grep -Eic 'speedtest|mirrorab|probe' || true
# atteso: 0
```

---

## 5. Criteri di accettazione

- [ ] Un probe non crea asset nel catalogo (o lo crea `NOT_INDEXABLE` con
      TTL).
- [ ] `source_id=RbqkMSu2Si4` enumera esattamente 40 clip.
- [ ] La cartella `Sauca Walka` non contiene più file `speedtest`/`mirrorab`/
      `probe` (spostati in quarantena).
- [ ] Un payload `probe=true` con destinazione di produzione viene rifiutato.
- [ ] I benchmark usano una cartella QA dedicata.

---

## 6. Note

- Il probe è stato creato durante la verifica del ticket 18; è un artefatto
  noto, non un clip editoriale.
- La quarantena dei file Drive è reversibile; la cancellazione definitiva
  richiede approvazione e backup.
