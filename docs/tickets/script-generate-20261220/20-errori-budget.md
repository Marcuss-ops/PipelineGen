# P0 — Evitare retry del piano audio respinto per budget editoriale

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-11](11-errori-terminali.md). [ValidateEditorialBudget](../../../internal/capabilities/scripts/audio/editorial_budget.go#L85-L101) restituisce errori testuali. [Il chiamante](../../../internal/capabilities/scripts/runner_phase_audio.go#L304-L310) li avvolge. Il messaggio registrato in [Villa](../2026-12-20-finaljob-post-segment-ordering.md) contiene la parola voiceover. Nella [classificazione](../../../internal/capabilities/scripts/runner_retry.go#L95-L134) questa parola può produrre VOICEOVER_FAILED che [jobs](../../../internal/capabilities/scripts/jobs/failure_class.go) tratta come provider. WORD_BUDGET_FAILED copre un altro errore. Il numero di retry effettivi va misurato.

## Correzione
1. Introdurre un errore Go tipizzato con motivo, metrica, valore, limiti e digest del piano per durata, clip audio, numero di posizioni ed epilogo. Preservare la causa con %w. Usare errors.As prima delle euristiche nel runner e classificare i quattro codici come deterministici per lo stesso piano.
2. Propagare errore del run al padre. [AudioCompilePhase](../../../internal/capabilities/scripts/runner_host.go#L85-L114) già chiama cancel. Tracciare le attività che non lo rispettano fino al completamento del join, fermare nuove prenotazioni, verificare conferma dei figli remoti e conservare checkpoint validi. Evitare di chiudere sotto goroutine ancora attive.
3. Testare il messaggio esatto EDITORIAL_EPILOGUE_DURATION_OUT_OF_RANGE measured final epilogue voiceover 0.0min, want 10-15min, gli altri tre casi e un vero timeout TTS. Verificare che soltanto il guasto transitorio possa riprovare a parità di input. Misurare il tempo da errore a rilascio degli slot e stato padre terminale.
4. Ripetere il canarino con ordine corretto in fe8e781, riutilizzando testo e audio validi. Accettare con zero nuove sintesi a causa del solo errore editoriale, nessun job orfano e una sola consegna.
