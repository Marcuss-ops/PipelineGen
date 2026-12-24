# TP-11 · Profilo editoriale unico e generatore payload corretto

**Stato:** PRONTO codice — payload rigenerati in verbatim con modello selezionabile, lint e preflight API verdi; submit live dopo deploy
**Priorità:** P0
**Area:** `ops/jobs/longform_batch_20261223/prepare_whack_fx_payloads.py`, payload Whack100, `docs/operations/script-generate-payload-schema.md`, `docs/operations/editorial-assets.md`
**Evidenza:** 23/12 i payload Whack100 sono stati rigenerati con errori editoriali e di contratto: stock della cartella **“Corrado Malanga”** invece del pool Whack, **clip non pertinenti** (Boosie/Sauce Walka) insieme alle clip Whack, **sottotitoli non in inglese**, **SFX e BGM assenti**, sottotitoli senza **stroke**, campo `media_mode` non riconosciuto da `payloadlint` (scoperto solo alle 10:04, dopo il lavoro). Richiesta esplicita: tre varianti con effetti diversi (chromatic aberration, bloom, glitch) ma leggeri, verbatim carico, testo in inglese con sottotitoli inglesi e stroke, SFX e BGM nel payload.

[Indice della wave](00-INDEX.md) · Correlati: [TP-07](TP-07-finestre-clip-microclip.md), [TP-02](TP-02-stock-bounds-registrazione-preflight.md), [SG-06](../script-generate-20261220/06-stock.md), [SG-09](../script-generate-20261220/09-profilo-editoriale.md), [SG-16](../script-generate-20261220/16-testi.md)

## Problema

I payload nascevano copiando un progetto precedente e modificando qualche campo a mano (script Python ad-hoc). Mancava un profilo editoriale esplicito che dichiarasse: lingua, sottotitoli, stile, effetti, SFX/BGM, cartella Drive, clip ammesse. Risultato: nessun gate se ne accorgeva (preflight verde sul pool sbagliato), il lint ha colto solo il campo `media_mode` non valido, e gli errori editoriali (clip fuori tema, subs non inglesi, audio povero) sarebbero arrivati fino al video finale.

## Dove intervenire

- [`prepare_whack_fx_payloads.py`](../../../ops/jobs/longform_batch_20261223/prepare_whack_fx_payloads.py)
- [`script-generate-payload-schema.md`](../../../docs/operations/script-generate-payload-schema.md) — schema campi audio/subs/effetti
- [`editorial-assets.md`](../../../docs/operations/editorial-assets.md) — alias canonici BGM/SFX
- `payloadlint` e preflight (`internal/capabilities/scripts/payloadcheck/`, `internal/capabilities/script/handler_preflight*.go`)

## Soluzione passo per passo

1. **Profilo editoriale obbligatorio.** Il generatore parte da un blocco `editorial_profile` esplicito (non da un payload copiato): lingua `en`, titoli, `verbatim`/`tone`/`guidelines`, effetti per variante (`chromatic_aberration` 2.5 px, `bloom` radius 16/intensity 0.4/threshold 0.85, `glitch` 0.36 — leggeri, non distraggono), sottotitoli bruciati inglesi con `stroke` nero width 4, `clip_start_sound_effects` (SFX), `background_music` con alias canonico (`bgm5`), cartella Drive progetto, elenco clip ammesse.
2. **Solo clip pertinenti dal catalogo indicizzato.** Costruire l'elenco clip via `POST /api/media/search` (`mode: ann`, filtro `source: youtube`, `media_type: video`, limite 40) con query Whack100/arrest/Aaron; unire più query e deduplicare per `asset_id`. Escludere esplicitamente Boosie, Sauce Walka e materiale fuori tema (il generatore deve fallire se l'elenco non è esattamente il set curato: 35 clip).
3. **Assenza di shuffle di cartella Drive.** Nessun `output.stock_bindings` che pesca una sottocartella stock: ogni visual è un `asset_id` certificato con cue inglesi; `drive_folder_id` e `drive_subfolder_name` restano del progetto Whack (`Whack 100 - <variante> - 2026-12-23-longform-v3 - clip-only fx-<fx>`).
4. **Nomi campo corretti.** Rimuovere `media_mode` se non è nello schema (usare `media_plan.mode = "clip_only"` o il campo canonico previsto); fare in modo che il generatore passi `payloadlint` **prima** di produrre i manifest. Nel working tree la rimozione è già applicata e il lint è passato (10:04Z).
5. **Verifica lingua e sottotitoli.** Il preflight deve fallire se `language`/`voiceover_languages` non sono coerenti con i sottotitoli richiesti e se manca `stroke` quando `mode=burn`. Aggiungere test: payload inglese con subs senza stroke → errore.
6. **SFX/BGM validati.** Controllare che gli `asset_id` di `background_music` e `clip_start_sound_effects` esistano nella registry editoriale (alias canonici) e siano assembly-ready; il preflight deve rifiutare alias inventati.
7. **Niente effetti pesanti.** Il generatore deve limitare i parametri FX al range leggero approvato; valori oltre soglia sono errore, non warning.
8. **Verbal/writing quality.** Rinforzare `tone`, `style`, `script_params.guidelines`: hook nella prima riga di ogni segmento, frasi corte, domande/stakes ogni 15–20 s, ritmo vario, citazioni dei clip esatte e attribuite, zero filler, payoff a fine segmento. Mantenere `source_text_verbatim=false` finché il conteggio parole non regge `min_total_words`, con quote verbatim quando presenti.
9. **Pipeline unica di generazione.** Il generatore deve: scrivere payload → lint → `VELOX_PREFLIGHT_ONLY=1` → manifest; e fermarsi al primo fallimento. Nessun submit automatico. I tre payload devono finire in `ops/jobs/longform_batch_20261223/payloads/` e i manifest in `manifests/fx-ready/`.
10. **Commit e prova.** Committare generatore, payload e manifest; registrare l'esito di lint e preflight di tutti e tre. Il test live (un solo submit per variante) si fa solo dopo TP-01/02/03/06/07 committati e distribuiti.

## Test da aggiungere

- Generatore: set di clip diverso dal curato → errore; clip Boosie presente → errore.
- `payloadlint` verde su tutti e tre i payload.
- Preflight: sottotitoli burn senza stroke → errore; `voiceover_languages` diverso dalla lingua dei subs → errore; alias BGM/SFX sconosciuto → errore.
- Preflight: effetti fuori range → errore.
- Verifica che i tre payload abbiano `payload_sha256` distinti e cartelle Drive corrette.

```bash
cd refactored
python3 ops/jobs/longform_batch_20261223/prepare_whack_fx_payloads.py
for p in ops/jobs/longform_batch_20261223/payloads/*-fx-*-cliponly.generate.json; do
  VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh "$p" whack100 || exit 1
done
```

## Criteri di chiusura

- [ ] I tre payload Whack100 superano `payloadlint` e il preflight reale senza errori bloccanti.
- [ ] Zero tracce di cartella stock Malanga, zero clip Boosie/Sauce Walka.
- [ ] Sottotitoli inglesi bruciati con stroke, SFX e BGM presenti e validati.
- [ ] Effetti leggeri, tre varianti distinte.
- [ ] Evidenza live: video Whack consegnato con audio/subs corretti.

## Non fare

- Non riusare payload di altri progetti come base senza azzerare stock, folder, lingua e audio.
- Non lanciare i tre job prima che i gate P0 siano committati e distribuiti.

## Stato operativo — 2026-12-23

- `prepare_whack_fx_payloads.py` rigenerato i tre payload `-cliponly` (35 clip Whack curate, niente Malanga/Boosie, sottotitoli inglesi burn con stroke width 4, SFX, BGM `bgm5`, effetti leggeri chromatic/bloom/glitch); default verbatim e modello selezionabile (vedi sotto).
- `payloadlint` verde sui tre envelope (solo warning `BEATS_PLANNED` attesi). `media_mode` rimosso/fuso in `media_plan.mode=clip_only`.
- 2026-12-23 (post-verifica verbatim/modello): `prepare_whack_fx_payloads.py` ora accetta `--model` (default `gemma4:e2b`) e `--mode verbatim|generated` (default `verbatim`). I tre payload `-cliponly` hanno `source_text_verbatim: true`, `model: gemma4:e2b`, niente `auto_beats`/pin di concorrenza, budget parola e durate derivati dal testo autoriale (2.707–2.757 parole, stima 39,6–39,8 min, contratto 30–45 min): il testo non passa più da Gemma e va diretto a voiceover/render.
- `payloadlint` sui tre payload: `ok — 3 envelope(s) checked`, zero warning.
- `VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh <payload> whack100` (con `VELOX_SKIP_LOCAL_PREFLIGHT=1` perché il servizio gira ancora con build dirty `a2b64265e`): `{"ok":true,"items":1,"clips":35,"final_job":true,"warnings":null,"errors":null}` per tutte e tre le varianti. Nessun job inviato.
- Resta: deploy del Producer (TP-14) e, al segnale esplicito dell'operatore, un solo submit per variante (mai i tre in parallelo).

**Evidenza live 2026-12-24 (server `d4daf1113`):** `whack100_arrested_v23` e `…-finaljob-v21` superano il preflight reale (`ok:true`, 48 clip, `delivery_mode=final_video`). Resta il submit live dei tre payload al segnale dell'operatore.

**Commit:** `(payload rigenerati in ops/jobs, escluso localmente da .git/info/exclude)` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
