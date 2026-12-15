# Budget editoriale, clip originali ed epilogo

**Stato** — PARZIALE — gate del payload e test implementati; il canarino Ep.01 deve certificare i tempi audio effettivi
**Priorità** — P0
**Collegati** — [03 · Durata e struttura](../garlasco-longform-20261214/03-durata-e-struttura.md)

## Richiesta attuale

L'utente ha definito il budget il 15 dicembre: circa **25–30 minuti di clip originali udibili**, seguiti da un **epilogo unico di circa 10–15 minuti**. I raccordi devono restare brevi. Non si riscrive l'intero payload o la modalità: si preserva la struttura approvata e si correggono i placement e le parti fuori misura. La durata vera si misura sugli artifact TTS, sul piano e sul file video; il conteggio parole è una stima iniziale.

La misura disponibile sul primo episodio indica 1.778 parole TTS = 11:51.2. Questa osservazione dà circa 150 parole/minuto per il TTS usato in quell'output; per questo la guardia usa 1.500–2.300 parole come intervallo provvisorio per un epilogo di 10–15 minuti. Non è una garanzia sostitutiva della misura runtime.

## Difetto osservato

- I vecchi video avevano circa 23 placement di audio originale; la narrazione risultava sproporzionata.
- L'epilogo arrivava a 1.800–3.250 parole, spesso usato per riempire il minutaggio.
- I raccordi di diverse centinaia di parole trasformavano ogni clip in un capitolo narrato.

## Correzione già implementata

`internal/capabilities/scripts/payloadcheck/editorial_budget.go` aggiunge un gate che si attiva sui payload longform o con epilogo:

- richiede i limiti di durata `min_duration_ms` e `max_duration_ms`;
- limita l'epilogo a 1.500–2.300 parole stimate;
- limita i raccordi narrati a 45 parole;
- richiede almeno 25 placement con audio originale e somma dichiarata di almeno 25 minuti;
- richiede `voiceover_only` quando si alternano clip originali e scene narrate;
- controlla la quota clip rispetto al minimo di durata dichiarato, perché `max_duration_ms` è un tetto e non il tempo-obiettivo.

I test `editorial_budget_test.go` verificano un episodio conforme con 32 clip e un caso respinto per durata clip/outro insufficienti. La guardia dei byte TTS associati al piano/master è in ticket 01 e 17 della serie.

## Payload canarino Ep.01

File: `ops/jobs/garlasco_serie10_20261214/payloads/garlasco-ep01-metodo-garofano-ris-canary1.generate.json`.

| Campo | Dato dichiarato |
| --- | ---: |
| Placement di clip originali | 32 |
| Durata originale dichiarata | 1.516 s = 25:16 |
| Raccordi | 18, da 22–32 parole |
| Epilogo unico | 1.810 parole, stima 12:02 sul TTS misurato precedente |
| Preflight API | `ok: true`, 51 clip, nessun errore |
| Job | Non inviato ancora |

## Prove ancora necessarie

1. Sul nuovo binario, ripetere il preflight API per il payload Ep.01. Deve mantenere 32 placement, circa 25 minuti di audio originale e il singolo epilogo.
2. Sul piano audio compilato, sommare soltanto eventi originali effettivamente udibili; non contare B-roll silenziato o finestre ripetute due volte.
3. Misurare separatamente durata TTS dei raccordi e dell'epilogo. L'epilogo deve stare fra 10 e 15 minuti; il tempo clip deve stare circa fra 25 e 30 minuti.
4. Misurare la durata MP4 e confrontarla con clip + raccordi + epilogo + introduzione e code. Non usare `jobs.duration_ms`, che è elapsed time di elaborazione.
5. Ascoltare il montaggio e verificare che la traccia originale delle 32 clip sia udibile e che nei raccordi non resti parlato originale sotto Giuseppe.
6. Solo dopo la revisione utente, applicare lo stesso criterio a un episodio successivo; non inviare gli altri nove in serie automatica.

## Gap aperti

- Il controllo dei minuti effettivi di clip/outro durante la compilazione del piano non è ancora una guardia di produzione; il preflight usa le durate dichiarate e l'MP4 fornisce la prova effettiva.
- La quota minima è un controllo secondario: non deve forzare parole extra o allungare l'epilogo. L'accettazione primaria è il budget temporale esplicito dell'utente.
- Il testo può superare il budget di parole e restare comunque troppo breve/lungo nel TTS: l'accettazione runtime deve basarsi sui millisecondi dell'audio, non sui soli target.


## Esito implementazione (15 dicembre 2026)

- `internal/capabilities/scripts/payloadcheck/editorial_budget.go` aggiunge `editorialBudgetErrors` (chiamata da `SubmissionErrors`): `DURATION_CONTRACT_MISSING` per longform, `EPILOGUE_WORD_BUDGET_MISSING`/`EXCEEDED` (1.500–2.300 parole), `RACCORDO_WORD_BUDGET_EXCEEDED` (>45 parole), `CLIP_PLACEMENT_BUDGET_MISSING` (<25 placement), `CLIP_AUDIO_BUDGET_SHORTFALL` (<25 min), `CLIP_SHARE_BELOW_MIN` (<50% della durata minima), `MIX_POLICY_REQUIRED`. I payload brevi restano invariati.
- `internal/capabilities/scripts/audio/editorial_budget.go` aggiunge `MeasureEditorialBudget` e `ValidateEditorialBudget`: verifica secondi totali 35–50 min, quota clip ≥60%, ≥25 placement distinti, epilogo TTS ≤6 min; è chiamata in `renderAndCertifyFinalAudio` per i piani longform.
- Test: `payloadcheck/editorial_budget_test.go`, `scripts/audio/editorial_budget_test.go` (verdi).
- Residuo operativo: correggere in place i payload della serie e misurare i secondi reali sul canarino (ticket 09).
