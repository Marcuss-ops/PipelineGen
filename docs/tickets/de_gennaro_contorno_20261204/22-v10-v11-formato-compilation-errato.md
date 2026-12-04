# V10/V11: formato consegnato diverso dalla compilation richiesta

**Status:** FIXED IN CODE (payloadlint --mode=compilation + template canonico) — rerun corretto in lavorazione
**Priority:** P1
**Area:** Script generation / compilazione clip / sottotitoli
**Observed:** 2026-12-04
**Jobs:** `job_1796388642247306280_0efd81c1`, `job_1796389170440295584_8098647a`
**Payloads:** `contorno-carte-caso-de-gennaro-v10.generate.json`, `contorno-arresto-1989-v11.generate.json`

## Errore

I video pubblicati non seguivano il montaggio di riferimento: usavano molte scene narrate generate invece di alternare breve raccordo e clip con audio originale; le clip non erano la compilation lunga richiesta; il burn-in dei sottotitoli era disattivato. Le due versioni erano editorialmente diverse da quella del giorno precedente.

## Causa

I payload v10/v11 furono costruiti da zero come longform narrati, senza riusare la struttura del job `contorno-carte-de-gennaro-long-coda-v5` del 2026-12-03. La verifica considerò il successo tecnico del rendering come se confermasse anche il formato editoriale richiesto.

## Correzione in corso

Rifare i payload copiando la struttura v5: 5 clip intro con audio originale; per ogni clip una descrizione da 15–35 parole seguita dalla clip integrale con `no_voiceover: true`; epilogo lungo di sei parti alla fine; sottotitoli burn-in attivi con stroke nero; grid attiva sulle clip. Riutilizzare gli asset già presenti e processati nel catalogo, verificare che le clip siano diverse da ieri e lanciare un job per volta.

I due MP4 errati restano conservati nella sottocartella di lavorazione e non nella cartella di consegna.
