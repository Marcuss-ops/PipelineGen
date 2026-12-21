# SG-42 · P0 · Proteggere la revisione corrente dagli eventi tardivi

Audit del 21 dicembre 2026 · Proposta aperta

Sul 51 [RecordWorkerAssetMediaEvidence](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/store/store_asset_identity_catalog.go#L58) calcola verified dai campi. Un ProbeStatus REJECTED accompagnato da MetadataVerified vero e campi completi può finire MEDIA_VERIFIED perché il secondo if sovrascrive il primo. L'UPSERT aggiorna tutto su conflitto del solo asset_id. [LookupAssetIdentity](https://github.com/Marcuss-ops/VeloxEditiingg/blob/fa8c59e434d113fbe3f8e0773146c693873993e0/DataServer/internal/store/store_asset_identity_catalog.go#L102) considera la freschezza entro 24 ore. Una scrittura tardiva rinnova anche il timestamp.

## Prova eseguita

SQLite in memoria con le colonne della query e asset_id come chiave primaria. Eseguito l'INSERT ON CONFLICT delle righe 92–93 senza modifiche, con valori sintetici. Inserire A, SHA di 64 cifre 1, revisione v2, tempo 1, MEDIA_VERIFIED. Poi A, SHA di 64 cifre 2, revisione v1, tempo 2, IDENTITY_ONLY. Dopo ogni commit logico leggere asset_id, asset_revision, verified_at e verification_status. Risultato osservato prima A/v2/1/MEDIA_VERIFIED e poi A/v1/2/IDENTITY_ONLY. La query permette la regressione. La prova non esercita i filtri gRPC né dimostra l'arrivo di questi eventi in produzione.

## Modifica

1. Rendere esclusivi gli esiti. Rifiuto esplicito o campi contraddittori bloccano la promozione. Dati di identità validi senza sonda danno IDENTITY_ONLY. Per MEDIA_VERIFIED richiedere flag coerente e campi obbligatori per tipo. Derivare booleano e stato dallo stesso risultato.
2. Assegnare una generazione persistente sul Master al cambio di binding sorgente. Correlare la richiesta in uscita alla generazione attesa, al worker e alla revisione del task. SHA e revisioni opache non indicano ordine temporale.
3. Separare le osservazioni storiche dal puntatore corrente. Salvare un evento una sola volta per richiesta, generazione e identificativo evento. In transazione aggiornare la proiezione corrente solo se la generazione coincide e l'identità corrisponde al binding atteso. In caso di conflitto di digest sospendere il riuso e risolvere la sorgente. Un vecchio evento non rinnova verified_at.
4. A parità di contenuto una risposta incompleta non declassa la certificazione. Un rifiuto esplicito concorrente apre una riverifica e blocca il riuso. Al vero cambio sorgente invalidare la vecchia proiezione anche se la nuova è ancora in attesa. I job già congelati mantengono il proprio digest.
5. Migrare con tabelle additive, lettura parallela e contatore eventi scartati per causa. Trattare i record privi di generazione come da riconfermare. Al rollback disabilitare il riuso dubbio e conservare la cronologia.

## Accettazione

Testare v2 poi v1, duplicati dopo riavvio, due worker, sorgente realmente sostituita, flag vero con REJECTED e scadenza oltre 24 ore. Il replay tardivo non modifica né revisione corrente né freschezza. Il cambio legittimo resta possibile.
