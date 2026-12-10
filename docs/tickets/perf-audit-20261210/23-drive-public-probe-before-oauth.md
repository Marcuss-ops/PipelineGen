# 23 — B6: fetch pubblico Google Drive prima della richiesta OAuth

**Stato:** fatto; richiede deploy del DataServer.

## Sintomo

Per ogni file Drive privato il Master tentava prima un download pubblico non
autenticato: fino a 5 redirect, il download del corpo HTML della pagina di
login e un errore tipizzato. Solo dopo usava il client OAuth che poteva
leggere il file. Il costo era su **ogni** asset privato.

## Causa

`VeloxEditiingg/DataServer/internal/assets/resolvers.go`, `driveResolver.Open`
(riga ~184): il blocco `publicDriveDownloadURL` + `openPublicDriveFile` veniva
eseguito sempre, prima del ramo `r.drive != nil`.

## Fix applicato

Il probe pubblico è ora dentro `if r.drive == nil`. Quando esiste un
downloader autenticato, la Drive API è l'unica via; i file con link pubblico
restano leggibili via API. Un deployment senza OAuth conserva esattamente il
vecchio percorso pubblico e i suoi errori.

## Verifica

```bash
cd VeloxEditiingg/DataServer && go build ./... && go test ./internal/assets/
```

Aggiungere un test con un fake `DriveDownloader` e un `http.Client` che fallisce
se viene chiamato: con `r.drive != nil` il client HTTP non deve essere toccato.

## Rischio residuo

Un file “chiunque con il link” potrebbe non essere visibile al principal OAuth
(es. service account senza permesso esplicito). In quel caso il fix fallisce
sul ramo autenticato invece di riuscire sul pubblico. Mitigazione: se il
principal è un service account, mantenere il fallback pubblico **dopo** un
`404/permission_denied` dell'API, non prima. Il deploy attuale usa OAuth
utente, per cui il percorso API è quello corretto.

## Rollback

Rimettere il probe pubblico fuori dal guard `r.drive == nil`. Costa una GET
inutile per ogni asset privato; da fare solo se il principal non può leggere i
file pubblici.
