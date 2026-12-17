# [P1] Budget longform: durata misurata, limiti editoriali e segment count coerenti

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#129](https://github.com/Marcuss-ops/PipelineGen/issues/129)

## Evidenza
Sono emersi `CLIP_AUDIO_BUDGET_SHORTFALL` (24.2–24.6 minuti contro 25), `EPILOGUE_WORD_BUDGET_EXCEEDED` (1556 contro 1350) e `SCRIPT_SCENE_TEXT_INVALID` (9–11 parole sotto minimo 12). Correzioni manuali del builder sono conflittuali con copertura visiva e limite scene.
## Soluzione
1. Un unico policy object versionato per tipo longform: target durata, minimo parlato originale, max parole epilogo, min parole raccordo, max segmenti, reuse budget e TTS profile. Builder e server condividono schema/policy, non magic numbers divergenti.
2. Calcolare durata clip da finestre effettive audio certificate, contando il parlato una sola volta per placement ammesso; stimare TTS con profilo/lingua e margine. Risolvere simultaneamente vincoli di copertura, numero scene e budget; report deficit se impossibile, niente allungamento artificiale o claim di durata inventato.
3. Esportare plan summary prima del submit e ricalcolarlo dopo TTS effettivo, prima dei render; bloccare violazioni o chiedere revisione editoriale. Evitare di tagliare parole o usare stock di altro progetto per colmare il deficit.
4. Certificare durata effettiva per categoria nel final manifest e ffprobe del MP4, includere rapporto clip originali/voiceover/epilogo.
## DoD
Fixture 24.2 min, 25 min, 1556 parole, raccordi da 9/12/15 parole, limite segmenti e pool insufficiente. Golden test di builder e preflight, durata 35–50 min dove richiesto, budget originale e outro rispettati sui byte finali. Collegato a docs/tickets/garlasco-risoluzione-20261215/02-budget-editoriale-e-outro.md.
