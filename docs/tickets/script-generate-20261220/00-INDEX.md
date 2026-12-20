# Script Generate — blocchi del 20 dicembre 2026

[Indice generale](../00-INDEX.md) · **18 aperti** · 9 P0 · 8 P1 · 1 P2

La serie riguarda il batch del 19 dicembre, i nuovi tentativi del 20 e i controlli della pipeline. Gli stati si riferiscono alle correzioni richieste. La creazione dei ticket non modifica la coda né certifica i video.

## Da dove iniziare

- **Prima di riavviare la vecchia coda** applicare la riconciliazione di [SG-13](13-coda.md). I 15 record pendenti puntavano ai file con stock Garlasco. Verificare prima eventuali revisioni e consegne successive.
- **Per sbloccare Villa** riprodurre [SG-01](01-durata-sorgente.md). Accorciare la finestra mantenendo lo stesso offset riproduce lo stesso scarto. Verificare poi tutte le posizioni con [SG-02](02-finestre-audio-video.md).
- **Per evitare un altro video errato** controllare fonti e stock prima del lavoro costoso. Validare i testi e misurare le durate effettive prima della composizione finale. La prova conclusiva è in [SG-18](18-certificazione.md).

## Registro

| Ticket | Priorità | Risultato verificabile |
|---|---|---|
| [SG-01 · Separare la durata fisica dal taglio nelle intro](01-durata-sorgente.md) | P0 | Accettare 1–14 s su un file di 14 s e respingere 1–15 s. |
| [SG-02 · Verificare audio e video per ogni utilizzo della clip](02-finestre-audio-video.md) | P0 | Segnalare il taglio fuori traccia anche quando è il più breve. |
| [SG-03 · Compilare gruppi di clip con audio e finestre indipendenti](03-gruppi-clip.md) | P0 | Montare fino a quattro clip per raccordo senza sforare i limiti. |
| [SG-04 · Condividere i controlli tra preflight, invio e rendering](04-preflight.md) | P0 | Respingere gli errori prevedibili prima del TTS. |
| [SG-05 · Impedire la selezione di clip estranee all’episodio](05-fonti-episodio.md) | P0 | Escludere le fonti fuori tema anche quando mancano minuti. |
| [SG-06 · Vincolare lo stock alla sottocartella corretta e al worker](06-stock.md) | P0 | Bloccare cartelle estranee, pool multipli e asset incompatibili. |
| [SG-07 · Verificare gli asset ammessi dal servizio remoto](07-asset-remoti.md) | P1 | Identificare il file rifiutato e riparare la registrazione. |
| [SG-08 · Verificare trascrizioni, lingue e traduttore prima del render](08-sottotitoli.md) | P1 | Intercettare prima del TTS tracce mancanti e traduzione indisponibile. |
| [SG-09 · Generare i payload da un profilo editoriale esplicito](09-profilo-editoriale.md) | P1 | Preservare il formato richiesto senza copiare progetti precedenti. |
| [SG-10 · Misurare separatamente clip, voce, epilogo e video finito](10-budget-durata.md) | P1 | Confrontare durate effettive e soglie senza arrotondamenti ambigui. |
| [SG-11 · Fermare i job con errori deterministici e mostrare la causa](11-errori-terminali.md) | P0 | Evitare attese al 70% e tentativi identici dopo un rifiuto definitivo. |
| [SG-12 · Riprendere dagli artefatti validi e distinguere le revisioni](12-ripresa.md) | P1 | Rifare soltanto il lavoro invalidato senza duplicare le consegne. |
| [SG-13 · Riconciliare la vecchia coda e serializzare gli invii](13-coda.md) | P0 | Escludere i payload superati e mantenere un solo video attivo. |
| [SG-14 · Attendere la consegna effettiva prima di segnare il video completato](14-consegna.md) | P0 | Preservare il booleano false e verificare il file finale. |
| [SG-15 · Isolare le release dai file di lavorazione](15-release.md) | P2 | Rilasciare un commit pulito senza spostare payload e stato della coda. |
| [SG-16 · Scrivere raccordi pertinenti e controllare le ripetizioni](16-testi.md) | P1 | Collegare ogni descrizione al contenuto mostrato e motivare i rifacimenti. |
| [SG-17 · Legare la certificazione al primo episodio della serie](17-certificato-serie.md) | P1 | Impedire che una prova vecchia o di un altro progetto sblocchi la coda. |
| [SG-18 · Certificare la catena completa su Villa, Argint e Subway](18-certificazione.md) | P1 | Verificare montaggio, durata e consegna di ogni video in sequenza. |

## Convenzioni di verifica

La base del codice esaminata è `63d635ef3`. I riferimenti alle righe della sessione indicano il file locale `codex-session-01a2925b-f6eb-75e2-b52f-535a413225e8.md` nella radice del workspace. I dati v15, il generatore `build_three_case_payloads.py` e `asset_facts_20261220.json` erano file locali di `ops/jobs/batch_20261219/` durante l’analisi. I test permanenti devono usare fixture riproducibili indipendenti da questi file.

**SG-01 e SG-14** includono difetti riprodotti localmente. In **SG-02** la perdita delle finestre multiple deriva dalla lettura del codice. In **SG-07** resta da identificare il ruolo preciso del file rifiutato. **SG-17** documenta un rischio dello script di certificazione. Il resto dei ticket distingue i dati osservati dalle modifiche proposte.

Le dipendenze riguardano la verifica conclusiva. Per chiudere un ticket registrare nel ticket stesso la revisione, i test eseguiti e il risultato di ogni criterio. Per le prove operative indicare la revisione del payload e il job verificato, senza segreti né URL firmati. La correzione del codice e la consegna del video sono verifiche distinte.

I comandi nei ticket sono destinati al collaudo dopo l’implementazione. Eseguirli da `refactored/`. Per verificare questo registro usare `bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/script-generate-20261220`.
