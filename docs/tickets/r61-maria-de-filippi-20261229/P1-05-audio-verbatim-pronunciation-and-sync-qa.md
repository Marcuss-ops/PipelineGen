# P1-05 — Verifica della traccia TTS, parole pronunciate e sync audio/immagini

**Stato:** APERTO  
**Priorità:** P1 — la traccia audio di R61 non è stata ascoltata durante la revisione  
**Repository:** `refactored/`, `RenderingGen/`

## Evidenza e limite

La revisione manuale fornita dall'utente segnala possibili anomalie a timecode non disponibili nel messaggio: «al 1000 1995», una pausa innaturale dopo «non inventare» e la possibile lettura «attività visite televisive». L'utente precisa di non aver potuto ascoltare l'audio; quindi non sono verdetti confermati. I quattro blocchi tecnici presenti nel testo R61 sono invece verificati nel payload e nel parlato indicato nella revisione.

R61 ha un MP4 disponibile (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`), ma il report editoriale/visuale non certifica intelligibilità, pronuncia, clipping, livello, pause o allineamento al parlato. La nota del canary deve restare «audio non verificato» fino a una prova sulla traccia effettiva.

## Causa strutturale e file per file

1. **`internal/capabilities/voiceover/verbatimcheck/verbatim_check.go`** — il controllo VTT/word coverage trova marker markdown, direttive, confini anomali e copertura parole. Non certifica pronuncia italiana, pause innaturali, parole omofone/composte o intelligibilità del file WAV/MP4.
2. **`internal/capabilities/audio/speech_timing.go` e `internal/kernel/audio/timing.go`** — possiedono i cue e i confini temporali, ma una sequenza monotona non dimostra che le parole siano state pronunciate correttamente né che l'immagine coincida con il nome/anno udibile.
3. **`internal/capabilities/audio/phrase_alignment.go` e `phrase_projection.go`** — localizzano frasi per gli overlay. L'allineamento va confrontato con le parole effettive della traccia, non solo con il testo authored.
4. **`internal/capabilities/voiceover/service/process_segment_timing_publish.go` e `process_segment_execution.go`** — il punto di pubblicazione della voce deve associare al segmento il transcript word-level effettivamente prodotto e l'identità/hash del file audio, così il gate non verifica un transcript appartenente a una take precedente.
5. **`internal/capabilities/audio/final_audio_output.go` e `loudness.go`** — validano/combinano l'output audio; aggiungere controlli di silenzio, clipping e loudness alla stessa identity di render usata dal report finale.
6. **`internal/capabilities/scripts/editorialgate/editorial_gate.go`** — il gate documentario riguarda principalmente overlay e contenuto visibile. Aggiungere un criterio audio esplicito, oppure un gate dedicato obbligatorio prima di `SUCCEEDED` per richieste editoriali.

## Modifica richiesta

1. Conservare per ogni take `source_text` version, voice/provider/model, audio SHA-256, transcript VTT/word cues e metadati di allineamento.
2. Eseguire il controllo di copertura già presente su transcript generato dalla take effettiva; aggiungere un diff normalizzato che segnali parole inserite, sostituite, omesse e parole composte italiane spezzate (per esempio una forma numerica letta come sequenza di token inattesa).
3. Calcolare pause tra cue e durate fonetiche; segnalare intervalli sopra soglia dentro una frase e pause inferiori/superiori ai limiti calibrati, senza correggere in automatico il parlato.
4. Se una verifica pronunciativa automatica è attiva, usare un ASR offline/CPU compatibile già approvato e confrontare il suo testo con il copione; VLM non è necessario. Se ASR è assente o confidenza insufficiente, dichiarare `audio_review=unverified` e non attribuire all'utente un ascolto che non è stato fatto.
5. Per date, nomi propri e sigle creare una lista di token critici da controllare (`28 agosto 1995`, Costanzo, De Filippi, Fascino PGT, C'è posta per te). Il confronto deve essere legato ai cue audio, così ogni data/immagine viene posizionata dopo l'inizio del cue nominato, con tolleranza documentata.
6. Il report video deve riportare `audio_sha256`, `source_text_sha256`, `transcript_sha256`, `word_coverage`, `critical_tokens`, `pause_outliers`, `peak/clipping`, `loudness` e `review_status`.

## Test richiesti

1. `internal/capabilities/voiceover/verbatimcheck/verbatim_check_test.go`: sostituzione/omissione/duplicazione di token e numero letto come token separati produce codici specifici; punteggiatura diversa non genera falso positivo.
2. `internal/capabilities/audio/speech_timing_test.go`: cue non monotoni, pause anomale e parole critiche non coperte sono rilevati con intervalli di confidenza.
3. Test di integrazione voiceover: il transcript e l'audio hash del report appartengono alla stessa take; una rigenerazione invalida il transcript precedente.
4. `editorialgate` o gate di finalizzazione: audio non verificato non può essere riportato `pass` come se fosse verificato; il report espone `unverified` o blocca la pubblicazione secondo la policy del job.
5. Golden fixture italiana con «28 agosto 1995», «attività televisive» e pause naturali; aggiungere fixture negative per «al 1000 1995» e pausa tra verbo e complemento.

## Criteri di accettazione

- La traccia completa viene ascoltata o controllata con prova automatica legata al file audio hashato.
- Nessuna pronuncia dubbia viene presentata come verificata solo perché l'ASR ha prodotto un transcript.
- Data, nomi e date visualizzate si allineano ai cue reali, con tolleranza registrata.
- Clipping, silenzio, pause e livello hanno un report riproducibile; nessun difetto audio critico è presente in un job marcato pubblicabile.
