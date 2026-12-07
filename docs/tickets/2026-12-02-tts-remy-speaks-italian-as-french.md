# Remy Edge TTS can return French for Italian narration

**Type:** TTS language validation / cache isolation defect  
**Observed:** 2026-12-02  
**Affected renders:** Gratteri r4 and r6; the prepared extended payload is r7

## Evidence

- The r6 voiceover rows are labelled `language=it` and use the requested `fr-FR-RemyMultilingualNeural` voice, but offline Whisper analysis of the delivered audio found French in 23 of 65 inspected windows (35.4%). Nine of 21 narration scenes contained at least one French window.
- A controlled set of 32 identical Edge requests was reported as 18 Italian and 14 French. This matches the mixed-language chunks seen in the render; the Edge voice can no longer be treated as deterministic for Italian.
- The voiceover pipeline synthesizes long narration in separate chunks. A wrong-language response can therefore appear inside a scene even when adjacent chunks are Italian.
- Existing Italian cache rows can contain French audio while still carrying the requested Italian language and Remy voice metadata. Reusing those rows would bypass any provider-side fix.
- The bridge's SSML experiments did not provide a reliable language control: `<lang xml:lang="it-IT">` yielded no audio, while setting only the root language remained nondeterministic.

## Mitigation

- Keep `fr-FR-RemyMultilingualNeural` for Italian, as requested.
- For a multilingual voice whose primary locale differs from the requested language, transcribe each synthesized chunk with the repository's local faster-whisper `tiny` model. Accept it only when the detected base language matches the requested language with probability at least `0.60`.
- Retry mismatched or low-confidence output up to twelve synthesis attempts. Long episodes contain many independent chunks, so this bounded retry budget reduces the chance that one chunk exhausts its retries and fails the entire job. If verification is unavailable or all attempts fail, fail the chunk and do not publish unverified audio.
- Change only the Italian Edge provider identity to `edge-tts:it-language-gate-v1`. This makes old Italian chunks miss the cache without deleting historical media rows or invalidating other language caches.

## Implementation references

- `scripts/bridges/edge_tts_bridge/language_gate.py` — mismatch detection policy and confidence threshold.
- `scripts/bridges/edge_tts_bridge/server.py` — local Whisper verification, retry loop, and fail-closed response.
- `scripts/bridges/tests/test_tts_language_gate.py` — language matching and retry-budget coverage.
- `internal/app/modules/voiceover/local_tts_router.go` — Italian-only cache identity revision.

## Acceptance

- A short Remy Italian sample is accepted only when Whisper detects Italian.
- French and uncertain chunks are discarded and retried; twelve failed attempts return an error.
- Unavailable local language verification returns an error rather than an unverified MP3.
- Italian cache rows from before the gate cannot be reused; other language cache identities remain unchanged.
- Re-render r7 with the existing Remy voice, then verify its generated narration windows and published master before delivery.

## Status

**CHIUSO (2026-12-02).** Mitigation implementata e deployata; r9 è il master
verificato dopo il gate.

- **Deploy:** fix `03165f47a` / build `b581b9578`, identità cache
  `edge-tts:it-language-gate-v1` attiva. r7, r8 e r9 sono `SUCCEEDED` con
  render intro localizzate.
- **Audit narrazione r9** (`job_1796238377430963940_e846be36`, audio finale
  2.227.167 ms): 13 finestre da 20 s distribuite su tutta la durata
  (45 s → 2.150 s) analizzate con faster-whisper `tiny`; tutte rilevate
  `it` con probabilità 0.95–1.00. Nessuna finestra francese.
- **Suite gate:** 7/7 test in `scripts/bridges/tests/test_tts_language_gate.py`
  passati (retry limitato, fail-closed su detection mancante, chunk francese
  scartato e retry italiano pubblicato).
- **Cache identity:** test Go del router voiceover passati.
- **Residuo:** l'esaurimento del budget di retry su episodi molto lunghi resta
  tracciato come problema 1 del ticket
  [de-gennaro-viral-video-generation-blockers](2026-12-02-de-gennaro-viral-video-generation-blockers.md);
  non riguarda la correttezza della lingua, che resta fail-closed.

## Rivalutazione Remy/Albano (2026-12-07)

La richiesta Albano/Romina ha richiesto un nuovo controllo, senza modificare il
provider live né pubblicare audio non verificato.

- Il `python3` risolto dal `PATH` del servizio usa `.venv-whisper` con
  `edge-tts 7.2.8`; il virtualenv di sviluppo e il virtualenv isolato usano
  `edge-tts 7.4.2`.
- Con 7.4.2 senza bridge, 18 campioni (incipit delle 6 scene, 100/250/500
  parole) hanno prodotto audio in 16 casi; un campione da 100 parole e uno da
  500 parole sono stati troncati. Le 16 detection tiny erano `fr`
  (0,982–0,992); il WER italiano
  forzato sui primi 20 secondi era 0,412–0,630. Un campione da 500 parole è
  stato troncato durante la risposta Edge.
- Con il bridge live 7.2.8 e `xml:lang="it-IT"` sulla radice SSML, tutti i
  18 campioni sono stati sintetizzati, ma le detection tiny erano ancora
  `fr` (0,981–0,993); il WER forzato sui primi 20 secondi era 0,431–0,630.
  La radice italiana non ha cambiato la resa misurabile.
- Per distinguere accento e lingua, faster-whisper `small` è stato applicato
  ai primi 100 vocaboli reali di ciascuna scena. La detection automatica era
  `fr` (0,861–0,969); la trascrizione forzata italiana era più vicina al testo
  originale, con WER 0,30–0,54. Questo indica che il solo classificatore
  automatico può sovrastimare il francese, ma non certifica l'intero audio né
  una corrispondenza testuale sufficiente per tutte le scene.
- Il tentativo con `xml:lang` annidato continua a non essere compatibile con
  l'endpoint Edge (chiusura WebSocket 1007). Nessuna deroga al gate è stata
  introdotta.
- Dato che dodici varianti hanno già ripetuto lo stesso mismatch, il budget
  live è stato ridotto a due tentativi (una sola variazione indipendente),
  mantenendo il rifiuto fail-closed. La suite aggiornata del gate passa 11/11.
- È stato aggiunto `scripts/bridges/remy_preflight.py`: prova 120 parole da
  una scena reale, riporta lingua, WER automatico e WER forzato italiano, e
  blocca la produzione se il WER forzato supera 0,25. La prova live è durata
  45,8 s e ha fallito (`fr`, p=0,870; WER italiano=0,367). Esecuzione:
  `PYTHONPATH=scripts/bridges .venv-whisper/bin/python3 scripts/bridges/remy_preflight.py --payload ops/jobs/generated/albano-romina-20261207-6scenes-r3-remy30.8c6d34da8236.json --scene scene-1-incontro`.
- Microsoft elenca ancora `fr-FR-RemyMultilingualNeural` fra le voci Azure
  multilingue e documenta il controllo SSML della lingua. Azure non è stato
  configurato né attivato: non risultano credenziali nell'ambiente e richiede
  autorizzazione ai costi.

**Esito:** le sei scene complete non sono certificate. Il job Albano non va
rilanciato finché il preflight con provider/voice Remy non supera sia la
verifica linguistica sia il confronto della trascrizione con il testo.

## Riallineamento runtime e prova per tutte le scene (2026-12-07)

Su richiesta di continuare esclusivamente con Remy, senza Azure:

- Il processo risolve `python3` dentro `.venv-whisper`; lì risultava
  `edge-tts 7.2.8`, sebbene `scripts/requirements-tts.txt` fosse già bloccato
  a 7.4.2. Il virtualenv effettivamente usato dal worker è stato aggiornato a
  7.4.2 e `pip check` non rileva conflitti.
- `scripts/requirements-whisper.txt` include ora il lock TTS, così la
  ricostruzione del virtualenv worker non può ripristinare una versione Edge
  diversa da quella dichiarata.
- Con Remy 7.4.2, patch radice SSML `it-IT`, e faster-whisper small su GPU,
  sono stati generati campioni da 120 parole per tutte le sei scene. Tutti
  sono stati rilevati come francese (probabilità 0,875–0,970). Il WER della
  trascrizione forzata italiana è 0,325 / 0,417 / 0,417 / 0,458 / 0,450 /
  0,367. La trascrizione italiana è più vicina dell'output automatico in tutti
  i sei casi, ma il confronto resta troppo impreciso per certificare la
  comprensibilità italiana richiesta.
- L'invio frase per frase non ha aiutato nel campione della scena 2:
  rilevamento `fr`, WER italiano 0,400. L'ipotesi di risolvere il problema
  solo accorciando i chunk è quindi scartata.
- Il preflight attuale mantiene soglia WER 0,25, quindi rifiuta i sei campioni.
  Non è stato allentato il gate, non è stato usato un'altra voce e non è stato
  inviato il job Albano.

**Esito aggiornato:** il runtime è riallineato a edge-tts 7.4.2, ma Remy su
Edge continua a non superare il controllo audio. Il job rimane in attesa di
una soluzione Remy verificabile; Azure e Diego restano esclusi.
