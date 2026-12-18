# 19 — [P2] Lo stock gestito dal Master forza x264 anche per piani candidati a NVENC

**Data:** 2026-12-17  
**Stato:** DECISIONE ANTICIPATA E MATRICE TESTATE in repository il 17/12; variante NVENC stock rinviata al gate economico live.

## Evidenza e impatto

In [`negotiateFinalJobHandoffIdentity`](../../../internal/capabilities/scripts/finaljob/final_job_plan_prepare.go)
qualsiasi binding stock gestito dal Master fa scegliere la lane canonica
libx264, perché il Producer in quella modalità non ispeziona i byte
effettivamente selezionati dal Master. Normalizzare le clip con Stock e
Clips Process funziona già per quella lane.
L'allowlist NVENC di RenderingGen può evitare il post-pass per un overlay
certificato, ma riattivarla da sola rende quell'overlay incompatibile
con un episodio che contiene stock x264. I due avcC certificati sono
`7201ce80…` e `fee62853…` nel
[registro media](../../../internal/kernel/media/assembly_contract.go).
Il [pacchetto di ricertificazione](../perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md)
documenta già i gate. Qui si copre il vincolo specifico dello stock
e il relativo costo a livello episodio.

## Soluzione passo per passo

1. Misurare i candidati. Prendere un episodio misto già certificato,
   inventariare tutte le posizioni e i byte realmente selezionati.
   Per ogni sorgente registrare numero di riusi, range, digest, costo
   della normalizzazione e disponibilità in cache. Stimare il costo
   ammortizzato di una variante NVENC per i soli asset bloccanti.
   Scegliere un campione in cui il risparmio sugli overlay possa
   superare creazione e conservazione delle varianti.
2. In staging, creare versioni NVENC soltanto per gli asset del
   campione. Conservare il master e la rendition x264, con legame
   al source digest e alla finestra certificata. Controllare
   l'avcC effettivo, GOP chiuso, frame count, timebase, inizio PTS
   e compatibilità delle finestre. Registrare le varianti attraverso
   il writer del catalogo e pubblicarle con il publisher canonico.
   Riutilizzare renditions già esistenti se conformi ai byte attesi.
3. Rendere esplicita la selezione su tutto il piano. Formare la lista
   di clip, derivati e stock concreti con digest e certificati già
   misurati. Se gli stock restano risolti dal Master, estendere
   prima il suo contratto affinché scelga esattamente quelle
   rendition e conservi l'avcC negoziato, oppure passargli fragment
   ref già certificati secondo il contratto esistente.
   Un pool con selezione ancora aperta mantiene la via x264.
4. Modificare il ramo che forza la lane solo dopo aver dimostrato
   l'identità delle sorgenti stock e il supporto di quel Master.
   Scegliere NVENC quando **tutte** le posizioni hanno la rendition
   richiesta, range copiabile e stesso avcC, comprese eventuali
   riserve o sostituzioni. Fissare questa decisione prima dei
   render overlay e propagarla insieme alla policy di cache.
   Versionare il piano e il supporto del worker. Se manca una
   rendition o una capacità del Master, scegliere x264 per
   l'intero piano prima del render.
5. In staging, attivare il remux NVENC per il piano esplicito,
   riusando la ricertificazione del worker prevista dal pacchetto.
   Richiedere a Producer e Master prova della stessa identità
   sui file effettivi. Un cambio di driver/binario richiede nuove
   misure, e un hash terzo richiede revisione di contratto e
   certificazione. Mantenere la modalità copy-only.

## Verifica, gate economico e rollback

- Matrice test su episodio tutto x264, episodio tutto NVENC compreso lo
  stock, mix di avcC, stock mancante, cambio variante dopo pianificazione
  e watermark di versione Master incompatibile. Il caso misto o
  incompleto deve selezionare x264 prima della GPU, oppure fallire
  il preflight con motivazione quando manca una via valida.
- Due run comparabili del medesimo episodio (x264 e NVENC omogeneo),
  con cache fredda e calda, parità audio/video, check dei passaggi e
  receipt dell'assemblatore con copia al 100% dove il piano è
  eleggibile. Misurare wall-time e spazio per variante. Chiudere
  come non conveniente se il guadagno sulla serie non ripaga il costo
  di preparazione e storage.
- Rollback per policy episodio al profilo x264, lasciando intatti gli
  originali e le rendition. Drenare prima del cambio di worker.

## Aggiornamento 2026-12-17 — decisione anticipata e matrice repository

- La decisione di identità dell'intero episodio è ora presa prima dei render
  overlay: `finalJobRequiredExtradataSHA256` blocca sulla lane canonica x264 i
  final job con stock binding o `media_mode=stock_only`, mentre un episodio
  tutto renderizzato lascia la negoziazione dalla byte census.
- La matrice testata copre: stock/episode lock canonico, piano tutto x264,
  piano NVENC omogeneo, mix di avcC (veto/rifiuto anticipato), stock mancante o
  non dichiarato, cambio variante dopo pianificazione (rifiuto prima della
  preparazione), identità non certificata.
- La produzione di rendition NVENC per i soli asset stock riusati resta
  **rinviata al gate economico** del ticket: non esiste ancora un contratto
  Master che selezioni rendition esplicite e la misura di wall-time/spazio su
  due run comparabili richiede staging live. Nessuna variante viene imposta al
  catalogo.

## Cosa resta da fare (gate economico live, 17/12)

La decisione anticipata x264 per gli episodi con stock è già attiva e testata;
la variante NVENC per lo stock resta **da misurare e non va imposta** finché
mancano contratto Master e prova economica:

1. **Inventario del campione.** Su un episodio misto già certificato elencare
   tutte le posizioni, i byte realmente selezionati, numero di riusi, range,
   digest, costo di normalizzazione e disponibilità in cache; stimare il costo
   ammortizzato di una variante NVENC per i soli asset bloccanti.
2. **Staging rendition NVENC.** Creare versioni NVENC solo per gli asset del
   campione, conservando master e rendition x264, legame a source digest e
   finestra certificata; verificare avcC, GOP chiuso, frame count, timebase,
   PTS iniziale e finestre; registrarle con il writer del catalogo e pubblicarle
   col publisher canonico.
3. **Contratto Master esplicito.** Estendere il contratto del Master affinché
   selezioni esattamente quelle rendition e conservi l'avcC negoziato (oppure
   passi fragment ref già certificati). Finché un pool ha selezione aperta, il
   piano resta x264; se manca una rendition o capacità del Master, scegliere
   x264 per l'intero piano prima del render.
4. **Due run comparabili.** Eseguire lo stesso episodio in modalità x264 e
   NVENC omogeneo, cache fredda e calda, verificando parità A/V, passaggi,
   receipt dell'assemblatore e copia al 100% dove eleggibile; misurare wall-time
   e spazio per variante.
5. **Decisione/rollback.** Chiudere come non conveniente se il guadagno sulla
   serie non ripaga preparazione e storage; in caso positivo attivare solo per
   policy episodio con piano versionato e supporto worker, drenando prima del
   cambio. Rollback: policy episodio al profilo x264, lasciando intatti
   originali e rendition.
