# Nuovi SFX Artlist — catalogazione 2026-12-27

Cartella Drive ricevuta: `New Sounds` (`1_XpLWZxkn91GvgT2kUehvsui5Om7rm-k`).
Conteneva 5 AAC reali (non cataloghi HTML), 48 kHz stereo, picco tra −4.5 e
−0.4 dBFS. Sono stati indicizzati nel catalogo SFX canonico con
`index-provided-sound-effects` (PostgreSQL media SSOT, già attivo nel container
`pipelinegen-postgres`). L'indexer ha spostato i file dalla cartella `New Sounds`
alle cartelle di famiglia canonica: è il comportamento atteso del catalogo.

| asset_id (Drive file id) | nome canonico | famiglia / subtype | durata | uso consigliato |
|---|---|---|---|---|
| `1bhqYP5ictexA0Z6zehBjV9IA30mgU5Y9` | Artlist Micro Accent 01 | misc / meme_accent | 213 ms | accento micro su taglio |
| `1qtleqepPsV9Bj3ZWJ07UbqSMijm01nZm` | Artlist Micro Accent 02 | misc / meme_accent | 255 ms | accento micro su taglio |
| `1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe` | Artlist Impact Accent 01 | impact / comic_impact | 383 ms | colpo/reazione |
| `1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI` | Artlist Transition 01 | transition / whoosh | 938 ms | transizione/cut |
| `1Xxsi56Zb11BIf8kcmsxGwWe11jmSYGUq` | Artlist Transition 02 | transition / whoosh | 938 ms | transizione/cut |

Le durate suggerite sono derivate dalla misura dei file, non da ascolto
umano: i nomi semanticamente descriptivi sono una prima ipotesi e possono
essere corretti in seguito senza cambiare gli asset_id.

## Verifica catalogo

Query su `media_assets` (SSOT PostgreSQL) per i 5 ID: `asset_kind=sfx`,
`source=sound_effect`, `category=file`, `lifecycle_state=ACTIVE`, e tutti e 5
soddisfano il predicato `soundEffectWhere` usato da
`PostgresSoundEffectPool.ListSoundEffectCandidates`. Quindi sono idonei come
`clip_effects.sfx.asset_ids` e come `audio.sound_effects[].asset_id`.

## Esempio payload

```json
{
  "clip_effects": {
    "seed": "artlist-wave-01",
    "sfx": {
      "enabled": true,
      "mode": "random",
      "probability": 1,
      "asset_ids": [
        "1bhqYP5ictexA0Z6zehBjV9IA30mgU5Y9",
        "1qtleqepPsV9Bj3ZWJ07UbqSMijm01nZm",
        "1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe",
        "1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI",
        "1Xxsi56Zb11BIf8kcmsxGwWe11jmSYGUq"
      ],
      "min_ms": 100,
      "max_ms": 1000,
      "gain_db": -6,
      "fade_out_ms": 40
    }
  }
}
```

I due effetti da 938 ms funzionano meglio con `max_ms=900` e un taglio con
almeno 1 s di finestra; i tre brevi sono adatti anche a finestre da 100–400 ms.
