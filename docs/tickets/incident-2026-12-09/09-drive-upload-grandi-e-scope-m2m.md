# 09 — Upload Drive >512 MB senza strumento canonico e pubblicazione YouTube bloccata da `m2m_scope_rejected`

**Data:** 2026-12-09
**Priorità:** P1 (doppio salto manuale su ogni video lungo; pubblicazione diretta impossibile)
**Area:** `refactored/cmd/admin/internal/drive/`, `internal/platform/drive/`,
`internal/platform/veloxsocial/`, Master/InstaEdit (scope M2M)
**Stato:** CHIUSO LATO CODICE — upload/verify/idempotenza/JSON/timeout risolti e testati; per lo scope M2M esistono ora il runbook operativo e la probe fail-closed. Residuo esterno: eseguire il provisionamento sul Master e le due probe live.

> **Esito 2026-12-09.** `bin/admin upload-drive-file` è il comando canonico:
> `--file/--parent/--name` (alias di `--input/--folder-id/--filename`),
> `--sha256` verificato sui byte locali, `--verify-md5` sul file Drive e
> `--resume` che usa `ConflictSkip` + chiave deterministica (stesso
> `sha256+nome` → nessun PUT, `"reused": true`). L'output JSON espone
> `file_id/name/size_bytes/sha256/md5/web_link/verified/reused`.
> `submit-and-poll.sh` stampa ora `drive_file_id` e `drive_link` nel riepilogo
> terminale; la procedura è documentata in
> `docs/operations/media-clip-discovery-and-review.md` (sezione >512 MB).
> Prove: `go test ./cmd/admin/internal/drive -run 'UploadDrive|Conflict'`,
> `go build ./cmd/admin/...` (verdi).
> **Non raggiungibile qui:** gli scope `jobs.submit` + `social.channels.read`
> della chiave `creator-77-master-01`, le due probe live, il test di contratto
> dei path Master/InstaEdit e il final job con `publishing_targets` su
> `@Gossipando`: sono configurazione/deploy remoto, non codice di questo
> repository. Nessun test di upload reale da 1 GB è stato eseguito (richiede
> credenziali Drive e un file reale).
>
> **Procedura pronta (2026-12-09).** Il passo 4 ha ora un runbook eseguibile:
> `docs/operations/m2m-scope-provisioning-and-probes.md` (inventario della
> chiave, rotazione con i quattro scope, installazione del secret sul Producer,
> matrice degli errori, rollback) e una probe dedicata
> `scripts/ops/verify-master-social-scope.sh` che verifica la lettura del
> catalogo con controllo negativo (senza header deve essere 401/403) ed esce
> 3 su `m2m_scope_rejected`, 4 se la route non è montata. La probe
> `jobs.submit` resta `ops/jobs/remote/verify-remote.sh`. Inoltre il mint
> canonico accetta ora `social.channels.read` (`knownM2MScopes` in
> `internal/platform/httpserver/routes_m2m_admin.go` e `VALID_SCOPES` di
> `ops/jobs/remote/provision-key.sh`), quindi non serve più mettere mano al
> database per concederlo. Verificato:
> `bash -n`, smoke test locale della probe (route non montata → exit 4,
> messaggio corretto) e `go test ./internal/platform/httpserver -run M2MAdmin`
> (incluso `TestM2MAdminKeysMintSocialChannelsScope`).
**Evidenza:**
il connettore MCP Drive rifiuta file >100/512 MB; i video da 30+ min pesano
785–1.065 MB → script `/tmp/*.sh`, doppio salto worker → locale → Drive, upload
abortiti e riavviati; la verifica diretta su `@Gossipando` riceve
`403 m2m_scope_rejected` (`client_id=creator-77-master-01`, mancano
`social.channels.read` e `jobs.submit`).

---

## 1. Due problemi distinti

1. **Trasferimento.** Non esiste un comando canonico per caricare un file
   grande su Drive con ripresa. Gli script ad-hoc sono la causa dei doppi
   salti e degli upload interrotti.
2. **Autorizzazione.** La chiave M2M del Producer non ha gli scope richiesti
   dal Master; inoltre il contratto dei path (`/api/v1/velox/*` lato client,
   `/internal/v1/*` lato server) non è verificato.

Il primo si risolve **dopo** #01: se il worker dichiara l'artifact e il
Producer lo consegna, l'upload è single-hop (`delivery.drive:
required|optional`). Il secondo è una configurazione + un test di contratto.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Rendere il single-hop la via normale

1. Con #01, il worker pubblica l'artifact e il Master lo consegna su Drive:
   non serve scaricare sul Producer e ricaricare.
2. Il payload deve dichiarare `output.delivery.drive`:
   - `required` (default): il job attende la pubblicazione Drive;
   - `optional`: consegna dal Master senza far rientrare il composito;
   - `none`: nessuna consegna.
3. `submit-and-poll.sh` deve stampare `drive_file_id` e `drive_web_link` nel
   riepilogo finale, così l'operatore non cerca l'ID nei log.

### Passo 2 — Comando canonico `bin/admin drive-upload`

File nuovi in `refactored/cmd/admin/internal/drive/drive_upload.go` e
registrazione in `cmd/admin` (stesso pattern di `ingest-stock-folder`).

```text
bin/admin drive-upload \
  --file /path/video.mp4 \
  --parent <folder_id> \
  --name "titolo.mp4" \
  --sha256 <hex> \
  --verify-md5 \
  --resume \
  --json
```

Comportamento:

1. Verifica locale: `stat`, SHA-256 (se `--sha256` è assente lo calcola e lo
   stampa), size.
2. Riusa `internal/platform/drive`:
   - `Uploader.PutFile(ctx, drive.PutFileRequest{...})`
     (`internal/platform/drive/uploader_put.go:119`);
   - upload chunked/resumable già implementato in
     `uploader_chunk.go`; il comando non reimplementa il protocollo.
3. Idempotenza: `IdempotencyKey` derivato da `sha256 + parent + name`
   (deterministico, non `date +%s`); `ContentHash` = SHA-256.
4. `--resume`: se esiste una sessione per la stessa chiave, riprende; se il
   file remoto esiste già con lo stesso hash, non ricarica.
5. Verifica post-upload: `GetFileMD5`/`GetFileMeta` e confronto size; con
   `--verify-md5` il comando fallisce se il MD5 remoto non coincide.
6. Output JSON:
   `{"file_id","name","size_bytes","sha256","md5","web_link","reused":bool}`.
7. Exit code: 0 ok, 1 verifica fallita, 2 uso, 3 file non trovato.

Test:

```bash
cd refactored
go test ./cmd/admin/internal/drive -run 'DriveUpload' -count=1
go test ./internal/platform/drive -run 'PutFile|Chunk|Resume' -count=1
```

Casi: file 1 GB sparse (chunk pianificati, nessun caricamento reale con fake
uploader), ripresa dopo errore a metà chunk, file già presente (reused=true,
zero PUT), hash mismatch (exit 1).

### Passo 3 — Eliminare gli script `/tmp`

1. Sostituire ogni `curl`/`jq` con `bin/admin drive-upload` o `velox`.
2. Documentare in `docs/operations/media-clip-discovery-and-review.md` la
   sezione "caricare un artifact >512 MB".
3. Aggiungere un test/giubba che cerca `drive.google.com/upload` o
   `mimeType=video` in `scripts/` e fallisce se compare un uploader ad-hoc.

### Passo 4 — Provisionare gli scope M2M

Lato Master (non nel repository del Producer):

1. Creare/aggiornare la chiave `creator-77-master-01` con **entrambi** gli
   scope: `jobs.submit` e `social.channels.read`.
   Il middleware `m2mJobsAuth` richiede `jobs.submit` **prima** di leggere lo
   scope del handler; senza di esso ogni route social risponde 403
   `m2m_scope_rejected` anche se `social.channels.read` è presente.
2. Verificare:

```bash
# catalogo canali (richiede entrambi)
curl -fsS "$MASTER_URL/api/v1/social/channels" \
  -H "Authorization: Bearer $M2M_KEY" | jq '.channels | length'

# submit di un job minimale
curl -fsS -X POST "$MASTER_URL/api/v1/jobs" \
  -H "Authorization: Bearer $M2M_KEY" -H 'Content-Type: application/json' \
  -d '{"type":"noop"}' | jq '.id'
```

3. Se il prodotto vuole separare lettura e submit, montare
   `GET /api/v1/social/channels` su un middleware che richiede **solo**
   `social.channels.read`; è un cambio di contratto e va fatto insieme al
   client, non dopo.

### Passo 5 — Chiudere il mismatch `/api/v1/velox/*` vs `/internal/v1/*`

1. Scegliere **una** superficie pubblica. Raccomandato: il client continua a
   chiamare `/api/v1/velox/*` e l'edge InstaEdit espone l'alias, documentato
   in `docs/operations/social-publishing-m2m-surface.md`.
2. Aggiungere un test di contratto che chiama ogni path usato da
   `socialclient` e fallisce su 404 (non solo sui tipi).
3. In assenza di alias, cambiare il client a `/internal/v1/*` e rimuovere i
   path vecchi in un unico commit, con test di regressione.

### Passo 6 — Pubblicazione diretta in `final_job`

Dopo i passi 4–5:

1. `publishing_targets` nel payload final job può risolvere il nome canale
   (`@Gossipando`) contro il catalogo del Master.
2. Aggiungere al preflight la verifica di publishability già prevista
   (`preflightPublishing`): un canale non pubblicabile deve essere un errore
   al submit, non un 403 dopo il render.
3. Test end-to-end: un video breve con `publishing_targets=["@Gossipando"]`
   arriva a `delivery_status=SUCCEEDED` con `drive_file_id` e `post_id`.

---

## 3. Criteri di accettazione

- [ ] Un artifact da 1 GB si carica su Drive con un solo comando, con ripresa
      dopo interruzione e verifica hash.
- [ ] Nessuno script ad-hoc di upload resta in `scripts/` o `/tmp`.
- [ ] La chiave M2M del Producer ha `jobs.submit` + `social.channels.read` e
      le due probe restituiscono 200.
- [ ] Il contratto dei path è verificato da un test che fallisce su 404.
- [ ] Un final job con `publishing_targets` pubblica direttamente su
      `@Gossipando` senza intervento manuale.
- [ ] Il riepilogo di `submit-and-poll.sh` mostra `drive_file_id` e link.

## 4. Rischi e rollback

- **Rischio:** il comando duplica il chunk uploader. **Mitigazione:** usa
  l'`Uploader` esistente, nessuna nuova implementazione HTTP.
- **Rischio:** allargare gli scope a una chiave usata da altri consumer.
  **Mitigazione:** documentare la chiave nel ticket ops e ruotarla se
  condivisa; il principio del minimo privilegio resta, ma `jobs.submit` è
  richiesto dal middleware per qualsiasi route social.
- **Rollback:** revocare i nuovi scope e tornare al delivery `optional`; il
  comando `drive-upload` è additivo e non tocca il percorso di render.
