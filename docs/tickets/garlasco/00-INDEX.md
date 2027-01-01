# Garlasco · blocchi dei job script.generate

[Checklist di implementazione](TODO.md)

[Indice generale](../00-INDEX.md) · 12 ticket Markdown · 10 P0 e 2 P1

## Perimetro

32 invii principali dal 31 dicembre 2026 alle 00:00 UTC fino al 1 gennaio 2027 alle 13:02 UTC escluso. 26 falliti, 4 riusciti con final_video_delivered=true su /api/jobs/{id}/full e 2 cancellati il 1 gennaio alle 14:42:36 UTC. Il flag attesta la consegna registrata. Disponibilità attuale su Drive e qualità audiovisiva non verificate. L'API espone build ca5624af4, la lettura del codice è su 4b86a5033. Non si assume la stessa build per ogni invio storico.

Ripartizione per primo errore, senza contare due volte i job misti. 12 durate TTS, 6 rifiuti del breaker, 2 indisponibilità IPC, 1 errore di correlazione del run, 1 hash discordante, 1 timing assente, 1 errore nativo senza dettaglio, 1 stallo prepared e 1 deficit di frame. Le schede includono anche le concause. Gli ID abbreviati sono gli ultimi otto caratteri.

## Ordine di lavoro

Prima rendere affidabili diagnosi e tentativi con GAR-10, 08 e 03. Per i dati intervenire su 01, 02 e 04. Per il worker verificare in sequenza disponibilità, backend, pubblicazione e avanzamento con 05, 07, 06 e 09. I punti esterni a PipelineGen descrivono contratti da verificare col produttore. Ogni scheda distingue le modifiche locali dal piano iniziale. I riferimenti di riga nella diagnosi puntano al codice prima della patch. Il server in esecuzione non è stato aggiornato.

- [GAR-01 · Misurare la voce prima di impegnare i render](01.md)
- [GAR-02 · Allineare il numero di frame dal piano al certificato](02.md)
- [GAR-03 · Impedire che il worker esegua la riga di osservabilità](03.md)
- [GAR-04 · Isolare la copia Drive con digest discordante](04.md)
- [GAR-05 · Verificare la disponibilità reale di Chronon prima del submit](05.md)
- [GAR-06 · Pubblicare insieme video e telemetria nativa del tentativo](06.md)
- [GAR-07 · Conservare la causa nativa e verificare la GPU prima del carico](07.md)
- [GAR-08 · Contare soltanto i fallimenti reali dello stesso piano](08.md)
- [GAR-09 · Recuperare le lane ferme in prepared senza duplicare il render](09.md)
- [GAR-10 · Separare la causa primaria dalle anomalie parallele](10.md)
- [GAR-11 · Impedire cue ASS di zero frame](11.md)
- [GAR-12 · Una sola segnalazione per unità fissa fallita](12.md)

## Riproduzione

Dalla radice di refactored usare SQLite in sola lettura. Il join recupera il payload effettivo, anche se il JSON operativo è stato aggiornato successivamente.

```sql
SELECT j.id,j.created_at,j.project,j.status,j.error,p.payload
FROM jobs j JOIN job_payloads p ON p.job_id=j.id
WHERE j.created_at >= '2026-12-31' AND j.created_at < '2027-01-01T13:02:00Z'
  AND j.parent_job_id='' AND j.type='script.generate' AND j.project LIKE 'garlasco%'
ORDER BY j.created_at;
```

Usare data/jobs/jobs.db.sqlite. Per GAR-03 confrontare anche outbox_events e il database di osservabilità indicato nella scheda. Per i due job cancellati consultare job_events ordinando per created_at. Alle 14:19:45 UTC c9dd99b2 riportava render 46/93 con 5 errori. Per 0fedbbb3 alle 14:05:22 risultava render 1/96 con zero errori. Queste misure intermedie non stabiliscono l'esito.

Nel checkpoint di Stasi delle 14:33 UTC erano presenti 18 segnalazioni intermedie, di cui 14 carenze di frame, 3 stalli prepared e un cue ASS vuoto. GAR-11 nasce da quest'ultimo riscontro. Il conteggio iniziale dei 26 job falliti esclude queste segnalazioni.

Alle 14:41 UTC il checkpoint riportava 24 segnalazioni per 13 unità distinte. GAR-12 risolve la doppia registrazione dello stesso fallimento. Entrambi i job sono poi passati a CANCELLED. Il registro dei job riporta l'evento di cancellazione senza specificarne la causa. Le osservazioni intermedie non vanno sommate ai 26 fallimenti terminali.

## Verifica dopo le correzioni

Eseguire i test descritti nelle schede, poi i package interessati e il gate del repository. Prima di un nuovo invio operativo usare VELOX_PREFLIGHT_ONLY=1 con scripts/submit-and-poll.sh sul payload corretto. Per i replay autorizzati usare lo stesso script, verificare certificati, assenza di doppie pubblicazioni e consegna in /full. Tenere i quattro successi come controlli.

| UTC | Job | Progetto abbreviato | Stato | GAR |
|---|---|---|---|---|
| 2026-12-31T18:15 | `job_1798740943638626802_028225f0` | novita | FAILED | 05 |
| 2026-12-31T19:02 | `job_1798743735064101456_bbabe164` | novita | SUCCEEDED | — |
| 2026-12-31T23:08 | `job_1798758516771579742_2621afd3` | sempio | FAILED | 03 |
| 2026-12-31T23:08 | `job_1798758521130419073_2347e714` | revisione | FAILED | 05 |
| 2026-12-31T23:09 | `job_1798758545241559408_c3a53b27` | 45mila | FAILED | 01 |
| 2026-12-31T23:13 | `job_1798758789478555864_161a7c14` | sempio | FAILED | 01 |
| 2026-12-31T23:19 | `job_1798759142432438025_a55247f4` | 45mila | FAILED | 01 |
| 2026-12-31T23:23 | `job_1798759397018516230_9907a6cc` | sempio | FAILED | 06 |
| 2026-12-31T23:24 | `job_1798759471012576606_97260879` | 45mila | FAILED | 08 |
| 2027-01-01T08:56 | `job_1798793790665348997_d32b964f` | revisione | FAILED | 08 |
| 2027-01-01T08:57 | `job_1798793821772247650_b848935d` | sempio | FAILED | 08 |
| 2027-01-01T09:02 | `job_1798794179356989940_acf4af15` | 45mila | FAILED | 08 |
| 2027-01-01T09:02 | `job_1798794179389321293_09ac1e08` | revisione | FAILED | 08 |
| 2027-01-01T09:02 | `job_1798794179412543874_518b4df7` | sempio | FAILED | 08 |
| 2027-01-01T09:14 | `job_1798794888332731823_b819924c` | 45mila | SUCCEEDED | — |
| 2027-01-01T09:14 | `job_1798794895364680030_07a37a05` | revisione | SUCCEEDED | — |
| 2027-01-01T09:16 | `job_1798794978959873647_3a03426c` | sempio | SUCCEEDED | — |
| 2027-01-01T11:02 | `job_1798801357017440282_6ecaaeab` | 45mila | FAILED | 01 |
| 2027-01-01T11:02 | `job_1798801357032539420_03e94305` | revisione | FAILED | 01 |
| 2027-01-01T11:02 | `job_1798801358602313735_c1a0aa2a` | sempio | FAILED | 01 |
| 2027-01-01T11:10 | `job_1798801813496161665_c0e6ae73` | 45mila | FAILED | 01 |
| 2027-01-01T11:10 | `job_1798801813507291129_b30a0b22` | revisione | FAILED | 01 |
| 2027-01-01T11:10 | `job_1798801813527716993_054fa84e` | sempio | FAILED | 01 |
| 2027-01-01T11:35 | `job_1798803312987707911_fe332da3` | aggiornamento | FAILED | 04 |
| 2027-01-01T11:37 | `job_1798803442081400908_1ce09462` | aggiornamento | FAILED | 07, 08, 10 |
| 2027-01-01T12:37 | `job_1798807060770047424_7439dde2` | aggiornamento | FAILED | 09 |
| 2027-01-01T12:51 | `job_1798807915994650125_35d32b16` | 45mila | FAILED | 01 |
| 2027-01-01T12:51 | `job_1798807915999790666_71361dfe` | revisione | FAILED | 01 |
| 2027-01-01T12:51 | `job_1798807916859389775_524a30cf` | sempio | FAILED | 01 |
| 2027-01-01T12:58 | `job_1798808292393531675_13113eb0` | 45mila | FAILED | 02, 09, 10 |
| 2027-01-01T13:01 | `job_1798808516341980439_c9dd99b2` | revisione | CANCELLED | 02, 09, 11, 12 |
| 2027-01-01T13:01 | `job_1798808516350770078_0fedbbb3` | sempio | CANCELLED | — |
