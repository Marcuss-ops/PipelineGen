# 01 — [P0] ClipRender: font realmente distinti, manifest SHA e copertura glifi sul file effettivo

**Stato:** aperto, da implementare o certificare. **Data:** 2026-12-18. **Scope:** ClipRender Producer 77; RenderingGen e Chronon3d coordinati. Non cambia l'assembly remoto. La verifica è statica su main e documentazione dei run precedenti, non un nuovo GPU test su host live.

## Evidenza verificata (main a5732619)
- internal/platform/renderinggen/clip_plan_mapper.go:545–586 contiene lookup reale di famiglie distinte (Poppins, Montserrat, Inter, Manrope, Oswald, ecc.) MA Impact, Anton, Bebas/Bebas Neue e Roboto sono esplicitamente mappati a FontMontserratBold: quattro richieste non producono quattro caratteri realmente diversi. Playfair Display mappa al file Italic; SF Pro Display al Regular; i variant weights registrati non sono tutti selezionabili.
- internal/kernel/script/output_spec_fonts.go:77–96 dichiara/controlla copertura tramite proiezione Poppins oppure Montserrat anche quando mapper usa Inter, Oswald, ecc.; è un gap dichiarato nel commento. Per l'italiano il rischio principale è font non voluto, per altri alfabeti la copertura può essere certificata sul file sbagliato.
- Burn usa font_ref con SHA reale (clip_plan_mapper.go:347–365), sidecar ASS non ha la stessa garanzia. font_assets.go registra file e calcola hash; queue_asset_prefetch.go dispone di self-heal objectstore. Il documento cliprender-styles-20261211/02 già registra il residuo manifest font. Non reimplementare la coda o il catalogo.
## Implementazione
1. Definire un registro unico versionato, dati pure condivisibili kernel/adapter, con family ID, alias esatti, font face/style/weight/axis, font asset ID, relative path, hash atteso, byte e licenza. Non includere font proprietari (es. Impact o SF Pro) senza diritto di distribuzione. Per Impact se non disponibile legalmente proporre variante open font esplicitamente nominata; non fingere che sia Impact. Ottenere file licenziati di Anton, Bebas Neue, Roboto e dei pesi reali approvati.
2. Far derivare preset, request validation, coverage guard, mapper, ASS e font prefetch dal medesimo registro. Conservare comportamento storico soltanto come alias compat esplicito, es. preset legacy, con resolved_font riportato; nuovo font esplicito deve corrispondere al reale file o ricevere 422/400 prima GPU. Eliminare substring generico e falso controllo su Montserrat.
3. Manifest assets/fonts versionato; al build/deploy verificare presenza, hash, metadata nome/peso, cmap dei caratteri/codici effettivi (accents italiani, punteggiatura, simboli, altri script dichiarati). Attestare RenderingGen capability/font_manifest_digest; preflight usa snapshot, non ricalcola intera flotta ad ogni job. Font bundle content-addressed, self-heal/retention pin, fail closed se file mancante o digest errato.
4. Risolvere font_ref definitivo PRIMA del cache hit; includere font digest/face/axes e renderer epoch nel fingerprint/receipt. Se font cambia invalidare solo variante interessata; test uguale nome ma differente bytes, niente cache falsa. Per sidecar consegnare asset font/manifest quando redistribuibile e dichiarare limiti visuali ASS (plate arrotondata, animazioni non equivalenti).
5. Esporre dall'endpoint styles i reali font selezionabili, alias/resolved family, disponibilità e peso; galleria golden su medesimi cue e sorgente. Non aggiungere secondo registro nel frontend.
## Accettazione
- Unit parity su ogni famiglia ammessa: selected font asset ID == glyph checker == mapper == font_ref receipt; assert Anton/Bebas/Roboto non siano Montserrat quando scelti come vere famiglie, o reject esplicito.
- Test missing file, hash modificato, alias legacy, font non licenziabile/non disponibile, accenti e mixed glyph, fallback approvato (mai silenzioso), cold/warm cache e sidecar.
- GPU canary con almeno Poppins/Montserrat/Inter/Oswald e 3 nuovi font approvati; stessa clip/cue e confronto golden dei glifi e receipt hash, nessuna collisione. Rollback al catalogo già certificato mantenendo nomi legacy espliciti. Collegare ticket 02/08/09 della wave cliprender-styles-20261211.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/147
