# Ripresa della sequenza e verifica della consegna Drive

**Stato** — PARZIALE — consegne clips riconciliate; resume idempotente e cut editoriali mancanti
**Priorità** — P1

## Evidenza

Il primo loop ha scritto `status=null` ripetutamente mentre Impronta aveva già consegnato. L’invocazione espandeva il token prima che il wrapper lo caricasse. La sequenza successiva con `set -e` si ferma al fallimento del primo video. I due episodi successivi erano in attesa nel processo shell, quindi definirli già in coda server era inesatto.

## Stato osservato

Nel database operativo, Impronta 35m v2 `job_1797268523493434342_d6fc7ac7` è `SUCCEEDED` con consegna Drive. Archiviazione 35m v2 `job_1797269995944320339_760b90b5` è `CANCELLED` durante la generazione delle voci. La shell sequenziale si è quindi fermata e non ha inviato Pedali 35m. Un successivo Impronta clips v2 `job_1797271538673620055_a6fadf3f` è `SUCCEEDED`; il suo audio master misura 35:42,018. I due episodi ancora mancanti devono avere manifest e chiavi distinte per riprendere senza affidarsi alla shell precedente.

La nuova sequenza clips v2 ha consegnato Archiviazione con job `job_1797275798582213310_2dc06a92` e Drive ID `1NGHORuCL4ZZHi-Q5iiweIoWgbTYjJjvK`. Pedali `job_1797276259275838535_a8e13a79`, dopo il render, è fallito definitivamente il 14 dicembre alle 19:35 UTC nel source-certify Master: l’asset `c39f75ecf4133f5e0e590b35ff29e88ffb9bf61861049f76b043416eb47a2647` non è stato risolto dal `master_asset_bridge`. Il wrapper ha registrato un esito terminale, ma non ha consegnato il terzo video. Il dettaglio tecnico è nel [ticket 15](15-master-source-certify-locator.md); la consegna Archiviazione inoltre richiede revisione editoriale prima di essere accettata.

Il retry Pedali clips v3 `job_1797277013369413915_00034d25` ha poi concluso `SUCCEEDED`, 42/42 render, `final_video_delivered=true`, Drive `1dF8vj5RLCXY0Y3-LExVu_qPU9g5vakJs`. Le tre consegne clips sono ora riconciliate, ma non sono i tre cut longform da 35–50 minuti e non hanno revisione editoriale approvata. Nessuna durata finale verificata è disponibile per Pedali v3.

## Correzione

1. Usare `scripts/submit-and-poll.sh PAYLOAD PROJECT IDEMPOTENCY_KEY TIMEOUT --await-delivery` per ogni episodio. Preparare un manifest locale di progetto, versione, digest, chiave e job ID effettivamente ricevuto. Riconciliare per chiave prima di reinviare quando il client perde la risposta.
2. Nel polling autenticato espandere il token nel comando interno al wrapper. Controllare HTTP, JSON e status riconosciuto, limitando i retry su errori transitori. Gestire timeout, fallimento deterministico, annullamento e server in attesa come esiti distinti.
3. Rispettare la lane disponibile. Un errore deterministico blocca il payload responsabile con motivo leggibile. La sequenza può continuare sugli episodi indipendenti dopo aver verificato che la lane e i servizi siano disponibili. Al riavvio, riprendere dal manifest e dal job server.
4. Considerare consegnato un episodio solo dopo conferma di `final_video_delivered`, URI Drive e verifica durata del file. Separare nello status gli episodi in attesa di submit, con un job ID, consegnati e falliti. Per l’ETA usare p50/p95 di run confrontabili nella fase osservata e dichiarare quando il dato manca.

## Prova di chiusura

Testare 401, 503, JSON privo di status, timeout del client con job ancora attivo, fallimento deterministico del primo episodio e interruzione dopo submit. Il riavvio ritrova l’ID originale, registra esiti di tutti e tre gli episodi e presenta soltanto link di file consegnati. Verificare poi durata e approvazione editoriale dei tre cut longform.
