# [P1] Preset effetti leggeri e plate: preview e certificazione percettiva prima del batch

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#131](https://github.com/Marcuss-ops/PipelineGen/issues/131)

## Evidenza
Un batch è stato annullato e rilanciato perché gli effetti erano troppo forti nonostante l'assenza di `EFFECT_NEARLY_INVISIBLE`. La documentazione `docs/tickets/effects-subs-plate-20261213/00-INDEX.md` prova correzioni per effetti invisibili e fingerprint plate; questo ticket copre l'altro estremo e la validazione visiva cross-repo.
## Soluzione
1. Definire preset soft per ogni effetto in unità native, con min percepibile e max confortevole per risoluzione/fps; non equiparare amount tra effetti diversi. Versionare contratto e preset, mostrare combinazioni e cap complessivo.
2. PipelineGen valida range, composizione e stile sottotitoli (contrasto, stroke, plate, safe area); RenderingGen/Chronon devono consumare esattamente il plan senza default che alterino intensità. Fingerprint include ogni parametro effettivo, font hash e renderer revision.
3. Render preview breve rappresentativa (chiara/scura, movimento, testo) a risoluzione target; mostrare A/B con sorgente, metriche pixel/temporali e approvazione umana. SSIM da sola non misura comfort; non usare flash aggressivi.
4. Bloccare submit batch se preset fuori policy; variazioni approvate per episodio; riuso scene solo con fingerprint identico.
## DoD
Golden frame e sequenze per chromatic, bloom, scanline, glitch, combinazioni, plate/stroke; misurare effetto non nullo ma sotto limite approvato. Test roundtrip JSON→plan→worker→Chronon; canarino visionato prima del batch. Coordinarsi con issue #119 per telemetria GPU, non attribuire al worker un bug non riprodotto.
