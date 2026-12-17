# [P0] Provenienza obbligatoria di clip, lingua e policy sorgenti anche dopo ANN

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#122](https://github.com/Marcuss-ops/PipelineGen/issues/122)

## Evidenza
Clip fuori dominio e inglesi sono arrivate in output nonostante preflight verde e blacklist di keyword. Il workaround ha ristretto la ricerca a un inventario Drive. Ticket precedente `docs/tickets/garlasco-longform-20261214/05-pertinenza-e-lingua.md`; questa è la certificazione di regressione, non una seconda implementazione del ranking.
## Implementazione
1. Definire nel request un policy scope esplicito (folder IDs ammessi, lingua originale, esclusioni di source/channel IDs, licenza/autorizzazione nota); rifiutare scope assente in modalità strict. Risolvere membership canonica via ID e parent ancestry, non regex su filename; paginazione e shortcut con regola esplicita.
2. Applicare filtri hard prima del ranking ANN, verificare di nuovo dopo hydration e al binding finale; non allargare implicitamente la ricerca in caso di carenza. Dedup per asset e source window; contare candidati e motivi esclusione. Distinguere lingua sconosciuta/mista/italiana sulla base di traccia originale, non lingua tradotta.
3. Integrare blacklist di fonte/canale e stato diritti; l'assenza di una fonte esclusa non costituisce licenza. Revisione umana per contesto/pertinenza e affermazioni su persone reali. Congelare manifest di provenienza con hash e ricontrollare prima del submit.
4. Coprire intro, cap, body, stock, epilogo e qualsiasi fallback, con diagnostica per segmento. Se pool insufficiente, stop con deficit, niente contaminazione.
## Accettazione
Fixture con keyword ambigua, lingua inglese tradotta, asset fuori cartella con score alto, shortcut, fonte vietata, pool insufficiente e membership cambiata. Zero asset fuori scope in manifest, render plan e MP4 campionato; regressione anche con fallback. Collegare issue #115 per la qualità semantica, mantenendo separata la policy hard.
