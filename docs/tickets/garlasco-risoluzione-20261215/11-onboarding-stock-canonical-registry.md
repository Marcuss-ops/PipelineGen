# Onboarding stock: canonical PostgreSQL AssetCommitter

**Priorità:** P1  
**Stato:** fix `onboard-folder` applicato; verifica build/integration pendente  
**Riferimenti:** `cmd/admin/internal/drive/onboard_folder.go`, `ingest_stock_folder.go`, `index_drive_clip.go`, [ticket 10](10-copertura-stock-epilogo.md)

## Sintomo

Il primo tentativo `admin onboard-folder` ha prodotto un report con tutti i 240 file in errore: `outbox.Dispatcher: canonical AssetCommitter is required`. Un successivo `ingest-stock-folder` ha dato lo stesso errore quando avviato senza la configurazione media PostgreSQL. La causa non era PostgreSQL spento: il processo admin partiva con `media_postgres_enabled=false` perché la variabile era nel `.env` del repository ma non nell'ambiente ereditato dal comando.

## Causa tecnica

La composizione admin crea l'outbox dispatcher prima che il canonical media writer venga collegato. `ingest-stock-folder` e `index-drive-clip` lo ricollegano a `persistence.AssetCommitter`; `onboard-folder` non lo faceva e poteva accodare richieste incapaci di scrivere nel registry canonico. In più, se l'ambiente disabilita il media PostgreSQL, il writer/committer non esiste: continuare la scansione genera un report rumoroso invece di un errore di configurazione immediato.

## Correzione applicata

- `RunOnboardFolder` ora richiede un `CanonicalAssetWriter` di tipo `persistence.AssetCommitter` e una connessione DB valida prima di iniziare il listing.
- Ricollega il dispatcher con lo stesso `EventsRepo`, `outbox.Manager` e committer canonicale usati dal percorso stock già funzionante.
- Se il backend manca, il comando termina prima di scrivere un report fuorviante e indica `PIPELINEGEN_MEDIA_POSTGRES_ENABLED` e `PIPELINEGEN_MEDIA_POSTGRES_DSN`.
- Per l'operazione canarino è stata verificata questa invocazione sicura (nessun valore DSN viene stampato): esportare `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true`, caricare il DSN da `refactored/.env`, quindi usare `admin ingest-stock-folder --normalize=false` sul sotto-pool già pronto.

## Criteri di accettazione

- [x] Il fallimento è stato ricondotto sia all'env CLI disattivato sia al dispatcher non ricollegato in `onboard-folder`.
- [x] La correzione del dispatcher e il messaggio fail-fast sono nel codice.
- [x] L'indicizzazione di una copia assembly-ready tramite `ingest-stock-folder` è riuscita (`indexed=1`, `failed=0`) con il media PostgreSQL esplicitamente abilitato.
- [ ] Compilare il nuovo binario admin e verificare `onboard-folder` su un file già presente nel registry (esito `unchanged`) e su un file nuovo assembly-ready (esito `indexed`).
- [x] Eseguire l'intera suite del package `cmd/admin/internal/drive` (verde).
- [ ] Verificare il nuovo binario `onboard-folder` su un elemento già registrato, uno nuovo e il fail-fast con media PostgreSQL disabilitato.

## Procedura operativa

1. Avviare il comando dalla directory `refactored` con le credenziali di Drive disponibili e `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true`.
2. Caricare il DSN dal file protetto `.env` senza includerlo in output/log/shell history.
3. Per file non assembly-ready usare prima un percorso di normalizzazione su copie o una cartella di output; non sovrascrivere gli originali senza una richiesta esplicita.
4. Verificare il report per conteggi `indexed`, `unchanged`, `needs_normalization`, `errors` e poi ripetere il preflight dell'esatto pool che verrà consegnato al Master.
