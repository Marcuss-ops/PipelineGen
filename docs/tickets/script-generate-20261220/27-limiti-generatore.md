# SG-27 · P1 · Limiti di script.generate e configurazione effettiva

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

## Scheda operativa verificata su fe8e781
| Ambito | Regola osservata |
|---|---|
| Segmenti | [Configurazione](../../../internal/platform/config/scripts.go#L237-L243) VELOX_SCRIPTS_MAX_SEGMENTS_CAP, default 50, zero normalizzato a 50, negativo disabilita. [Validatore](../../../internal/capabilities/scripts/usecase/gencore/payload_validator.go#L135-L149) conta script_params.segments per item. Alcuni [generatori batch](../../../ops/jobs/boosie_fredo_rapdaily_20261219/build_boosie_fredo3.py) assumono 100. Valore sul server da leggere. |
| Narrazione | [Contratto](../../../internal/kernel/script/narration_contract.go#L157-L217) base 12 parole per scena narrata ordinaria. Intro autoriale e no_voiceover esenti da quel minimo. Il budget effettivo dipende da target, minimo, massimo e tolleranza. |
| Limiti stretti | [Submit](../../../internal/capabilities/scripts/payloadcheck/payloadcheck.go#L266-L294) per target da 60, esclusi intro e no_voiceover, con minimo esplicito e limiti coerenti, segnala minimo oltre 70% del target o intervallo dichiarato inferiore a 25 parole. Esempio target 100, minimo 75 da correggere. |
| Longform | [Budget](../../../internal/capabilities/scripts/payloadcheck/editorial_budget.go#L10-L100) soglia 35 min su minimo o massimo dichiarato con contenuto pertinente. Epilogo aggregato 900–1350 parole, raccordo narrato massimo 45. [Audio finale](../../../internal/capabilities/scripts/audio/editorial_budget.go#L81-L101) epilogo 10–15 minuti misurati. |
| Finestre | [Risolutore](../../../internal/kernel/script/clip_window.go#L16-L67) valori non negativi, durata zero fino alla fine se nota. Inizio zero e durata positiva indicano clip intera con tolleranza catalogo 250 ms. Un taglio esplicito in questa funzione richiede inizio positivo. Non inventare offset o usare la tolleranza per coprire frame mancanti. |
| Tentativi | [Run](../../../internal/capabilities/scripts/runstate/run.go) MaxRetries 3. La rigenerazione di un singolo segmento ha una configurazione distinta. Vedere SG-28 per la discrepanza. |

## Implementazione
1. Esporre nel preflight un blocco versione build, versione regole, cap letto dal validatore attivo, limiti per segmento e lingua, contatori utilizzati e rimanenti. Ricavare i dati dalle funzioni di produzione evitando una seconda tabella runtime.
2. Generare da questo contratto la scheda nella documentazione operativa e collegarla allo schema payload. I generatori batch devono leggere il cap della destinazione e verificare il payload definitivo, senza assumere 100 o troncare segmenti.
3. Distinguere numero di segmenti, inserimenti, scene espanse e render per lingua. Includere percorso campo e valori atteso/ricevuto. Mostrare anche le verifiche rinviate.
4. Test parametrizzati su configurazioni 50, 100 e disabilitata, N−1/N/N+1, 59/60 parole target, 70/71%, intro e tagli al confine, epilogo in più parti. Fallire in CI se documentazione generata e validatore divergono.
