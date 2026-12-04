# Compilation carte v2e: Remy rilevato come francese su testo italiano

**Status:** MITIGATED in v2h + ROOT-CAUSE FIX IN CODE — rilevamento su campione di 10 s
**Priority:** P1
**Area:** TTS / voice language verification / Remy multilingual
**Observed:** 2026-12-04T14:45Z
**Job:** `job_1796395466480460823_bf0f301d`
**Payload:** `contorno-compilation-carte-de-gennaro-v2e-20261204.generate.json`

## Errore

La sintesi con `fr-FR-RemyMultilingualNeural` viene rifiutata dalla verifica
lingua del bridge:

```text
synthesize returned 422:
voice language mismatch after 3 synthesis attempts:
expected it, detected fr (0.99)
```

Scene osservate: `contesto-01` (fr 0.99), `contesto-09` (fr 0.97) e
`contesto-14` (fr 0.99). Dopo tre tentativi il provider usa il fallback:

```text
voiceover TTS primary voice failed; fallback voice succeeded
primary_voice=fr-FR-RemyMultilingualNeural
fallback_voice=it-IT-DiegoNeural
```

Il job continua con il fallback, ma perde la voce primaria e produce un mix di
voci nella compilation.

## Causa probabile

La verifica lingua del bridge classifica come francese un testo italiano breve
o ambiguo; `RemyMultilingualNeural` è una voce multilingue e il detector non
ha abbastanza segnale. Il controllo è più severo della sintesi: rifiuta una
voce che pronuncia correttamente l’italiano.

## Esito parziale (2026-12-04 14:53)

Il job v2e ha completato il voiceover usando il fallback Diego sulle scene
classificate francesi; non è fallito per lingua, ma in `COMPILING_AUDIO` per
la finestra della clip 13 (ticket 32).

## Prossimi passi

- Verificare quante scene usano Diego nel payload v2f.
- Per i contesti brevi usare direttamente una voce italiana, oppure allentare
  la verifica lingua per le voci multilingual con una soglia/allowlist.
- Aggiungere un test con testo italiano breve che oggi viene classificato
  francese.

## Follow-up (2026-12-04 15:25)

Nel v2g il fallback Diego è andato in timeout dopo un nuovo rifiuto Remy. Il v2h ha completato il voiceover con paragrafi dell’epilogo più brevi e il video è stato pubblicato; il detector Remy/fr resta un problema di sistema separato.
