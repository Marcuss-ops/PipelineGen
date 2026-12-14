# CAS: verificare i permessi del consumer prima del render

**Priorità:** P0
**Stato:** PREFLIGHT LOCALE IMPLEMENTATO — pubblicazione/ricertificazione e verifica live ancora aperte
**Area:** pubblicazione/lettura asset CAS, preflight script/final job

## Evidenza

Nel run Garlasco del 14 dicembre un job ha consumato circa 1.298 s e poi è
fallito perché il file CAS non era leggibile (`permission denied`). La nota
operativa in `ops/jobs/garlasco_revisione_20261214/README.md` dice che i file
erano stati ricertificati come `root` e riportati a `pierone`; senza quel
passaggio il render falliva. Il fix manuale ha ripristinato la produzione, ma
non impedisce che ownership errata ricompaia alla prossima pubblicazione o
ricertificazione.

## Soluzione per filo e per segno

1. Tracciare il record/asset fino al consumer effettivo: Producer locale,
   subprocesso renderer o Worker remoto. Un `stat` dal processo Producer non
   prova l'accessibilità dal Worker se il path/mount è diverso.
2. Nel punto preflight più vicino al consumer, provare `open` in sola lettura
   con l'identità reale del servizio che leggerà il file; verificare anche la
   risoluzione dei componenti genitori e l'apertura del file, non solo
   `os.Stat`/esistenza.
3. Se il consumer è sullo stesso host, leggere il minimo necessario per
   verificare il contenuto immutabile (dimensione/SHA già certificati); se è
   remoto, verificare la receipt di staging e l'accesso con la credenziale/
   identità reale del worker, non simulare il controllo localmente.
4. Restituire un errore tipizzato e non-retryable per `permission denied`, con
   asset ID, hash e consumer; interrompere il job prima di TTS/render costoso.
5. Correggere il singolo punto di pubblicazione/ricertificazione che assegna
   ownership errata. Applicare ownership/gruppo/ACL minimi richiesti dal
   servizio; niente `chmod 777` generalizzato né `chown` manuale come runbook
   ordinario.
6. Tenere fail-closed il preflight se l'identità consumer non è verificabile;
   non trasformare un check non eseguito in un verde.

## Criteri di accettazione

- [ ] Il path del CAS è apribile in lettura dall'identità effettiva del
      processo consumer prima di iniziare TTS o render.
- [ ] File mancante, ACL su directory genitrice e file non leggibile producono
      un errore chiaro prima del lavoro costoso.
- [ ] Il controllo non si limita a `exists`/`stat` e lega il risultato
      all'asset/hash immutabile atteso.
- [ ] Il percorso di pubblicazione crea file leggibili dal consumer senza
      interventi manuali e senza permessi globali.
- [ ] Test end-to-end del preflight e canary sul Producer/Worker effettivo.
- [ ] Un nuovo job identico non fallisce più a fine render per permessi CAS.

## Identità del consumer verificata

Per il path locale del Producer, il servizio è attivo su questo host con
`User=pierone`, UID/GID 1001; anche l'esecuzione della verifica usa UID 1001.
Il log del caso Garlasco documenta il `permission denied` nel materializer
locale e la ricertificazione eseguita da root, seguita dal ripristino
dell'owner `pierone`. Il gate viene quindi collocato nel `ProbeClip` eseguito
prima delle fasi costose, sullo stesso host e con l'UID del Producer.

Il controllo precedente usava `os.Stat` e accettava un file esistente anche se
il Producer non poteva aprirlo. `probeLocalLocation` ora apre in sola lettura e
poi fa `Stat` sul descrittore; fallisce con messaggio esplicito sia per file
non leggibile sia per directory genitrice senza permesso di attraversamento.
Le URI object-store/HTTP restano fuori dal controllo filesystem. Test dedicati
coprono file mancante, directory, file `mode 000`, directory genitrice `mode
000`, file valido e URI remota.

Il codice applicativo non corregge ownership con `chown` né allarga i permessi:
la causa osservata è una ricertificazione manuale sotto root. Le nuove
pubblicazioni del Producer restano create dal processo `pierone`; le procedure
di riparazione/ricertificazione devono essere eseguite con la stessa identità
o ripristinare owner e ACL minimi prima di rimettere l'asset in READY. Il
preflight impedisce ora che una ricorrenza venga scoperta dopo il render, ma
non può validare un mount del Worker remoto: per un consumer remoto serve il
canary sul Worker 57.

## Stato criteri

- [x] Probe locale prima del render, con `open` effettivo come Producer UID.
- [x] File mancante, file non leggibile e directory genitrice inaccessibile
  falliscono con diagnostica chiara.
- [x] URI remote non vengono rifiutate da un controllo filesystem locale.
- [x] Test package eseguiti con UID POSIX 1001: file non leggibile e genitore
  non attraversabile falliscono; file valido e URI remote passano.
- [x] Diagnostica locale contiene clip/asset ID, SHA-256 registrato e consumer
  (`Producer service`).
- [x] `CreatorLocalSourcePreflightError` espone `PreflightCode()` stabile e
  `IsRetryable() == false`, preservando la causa OS con `Unwrap`.
- [x] `RunMediaPreflight` conserva quel codice come categoria strutturata e
  mantiene l'asset ID nel report (`TestRunMediaPreflightPreservesTypedClipFailureCode`).
- [ ] Replay live per verificare che il preflight preceda `generate` sul
  Producer aggiornato.
- [ ] Canary Worker 57 se il consumer effettivo del path è remoto.
