# 09 — Voce italiana affidata a Remy `fr-FR` + gate Whisper sulla CPU

**Data:** 2026-12-07
**Priorità:** P1 (qualità del prodotto + 529% di CPU per la verifica)
**Area:** `refactored/config.yaml`, TTS Edge, gate lingua
**Impatto:** tutte le consegne italiane usano
`fr-FR-RemyMultilingualNeural`; il gate faster-whisper costa centinaia di %
di CPU e allunga il voiceover.
**Stato:** WONTFIX (2026-12-07) — decisione di prodotto: la voce resta `fr-FR-RemyMultilingualNeural`. Il gate lingua resta necessario.
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

`config.yaml`:

```yaml
# riga 214
- { code: it, enabled: true, ..., edge_tts_voice: fr-FR-RemyMultilingualNeural }
# riga 229
- { code: fr, enabled: true, ..., edge_tts_voice: fr-FR-RemyMultilingualNeural }
# riga 461 (fallback)
it: it-IT-DiegoNeural
```

Le consegne del 2026-12-06 riportano metadati `language: it` ma
`voice: fr-FR-RemyMultilingualNeural` su tutti i video. Il ticket #05 ha
corretto l'SSML e aggiunto il fallback `it-IT-DiegoNeural`, ma la voce
**primaria** italiana è rimasta francese.

Sul host, `tts_edge_server.py` gira al **529%** di CPU (769% durante
l'audit): parte di quel costo è il gate faster-whisper che verifica che Remy
non abbia parlato francese.

## Causa

Remy è una voce multilingue: con il locale SSML corretto legge italiano, ma
resta una voce `fr-FR` e richiede una verifica di lingua a valle. La voce
nativa `it-IT` esiste già come fallback e non richiede il gate. La
configurazione non è stata invertita dopo il fix del ticket #05.

## Fix

1. **Primaria italiana nativa**: impostare per `it` una voce `it-IT-*`
   (es. `it-IT-DiegoNeural`, o una voce neurale italiana migliore se
   disponibile). Lasciare Remy solo per `fr`.
2. **Gate condizionale**: eseguire faster-whisper solo quando
   `voice_locale != target_language` o quando la voce è multilingue. Con una
   voce nativa il controllo è ridondante.
3. **Cache TTS** per `(testo, voce, prosodia, locale)`: i retry non devono
   risintetizzare le stesse scene.
4. **Metriche**: `tts_language_mismatch_total`, `tts_cpu_ms_per_1k_chars`,
   `tts_cache_hit_total`.
5. **Validazione**: il preflight rifiuta una voce il cui locale non
   corrisponde alla lingua richiesta, a meno di una deroga esplicita
   documentata.

## Criteri di accettazione

- Nuova consegna: metadati `voice: it-IT-*`, `language: it`.
- Zero retry dovuti a lingua rilevata errata.
- Voiceover 6 scene ≤ 90 s con CPU TTS < 200% (da 529%).
- Il fallback non è mai uguale alla voce primaria.

## Decisione di prodotto (2026-12-07)

L'operatore ha chiesto di **lasciare la voce francese**, confermandolo il
2026-12-07 con una motivazione di qualità percepita: `fr-FR-RemyMultilingualNeural`
**suona meglio** della voce italiana nativa disponibile (`it-IT-DiegoNeural`).
Non si applicano quindi né la modifica ai quattro config né l'aggiornamento del
pin `internal/platform/config/multilingual_voice_defaults_test.go`, che continua
a fissare `it: fr-FR-RemyMultilingualNeural`.

Conseguenza tecnica: il gate faster-whisper **resta necessario**, perché
verifica che Remy non abbia parlato francese. Il suo costo CPU (529–769%)
è il prezzo della voce scelta, non un difetto da rimuovere con una voce
nativa.

Ottimizzazioni compatibili con la decisione, da riprendere solo su richiesta:

- ~~cache della sintesi per `(testo, voce, prosodia, locale)`~~ — **già
  presente**: `BuildVoiceoverContentFingerprintV4` include hash del testo,
  lingua, voce, identità del provider, rate effettivo e policy di timing/silence
  (`internal/capabilities/voiceover/service/process_segment_fingerprint.go`),
  con lookup cross-run su `voiceovers.fingerprint`;
- gate di lingua sul primo tentativo o a campione, non a ogni scena;
- metrica `tts_cpu_ms_per_1k_chars` per misurare il costo reale.

Nota: i retry del gate alternano di proposito la prosodia (±6%/±12%, ticket
`produzioni-20261206/05`), quindi per costruzione non riusano la cache del
tentativo precedente. È una scelta di robustezza, non un miss involontario.

## Verifica

- Generare un payload di 2 scene e ispezionare
  `result.voiceovers[].voice` / `.language`.
- `ps` durante il voiceover: un solo processo Python, CPU dimezzata.
