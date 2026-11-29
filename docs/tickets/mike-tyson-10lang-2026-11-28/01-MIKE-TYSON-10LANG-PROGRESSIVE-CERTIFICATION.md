# Mike Tyson multilingua — certificazione Stage 0 EN/IT

**Data:** 2026-11-28  
**Esito:** Stage 0/0.5 completato per EN e IT. Entrambi i job locali e i rispettivi final job Master sono `SUCCEEDED`; i due MP4 sono pubblicati su Drive.

## Fix distribuito

I frammenti video preparati dal producer avevano `asset_id=<sha>` ma `asset_key=SHA256:<sha>`. Il Master risolve la chiave runtime con l'identificatore SHA grezzo, quindi i frammenti non corrispondevano alle chiavi pubblicate e la risoluzione ripiegava su `master_asset_bridge`.

La preparazione ora imposta `AssetKey` allo stesso valore grezzo di `AssetID`. I segmenti stock con una sorgente concreta restano sul fetch remoto del Master e non vengono scaricati/tagliati/ricaricati localmente; i frammenti di clip e overlay continuano a essere preparati e certificati localmente.

Implementazione e test: `internal/capabilities/scripts/finaljob/final_job_plan_prepare.go` e `internal/capabilities/scripts/final_job_plan_prepare_test.go`.

- Commit deployato: `803984c2c` (`fix final job asset identity and remote stock preparation`).
- Build `bin/pipelinegen`: SHA-256 `cc1830b68dc75eb7c1cf4b547420e953e23e1b73a71a3a23040246d60cebb682`.
- `scripts/systemd/pipelinegenctl restart-verify`: PASS; `/ready` e Drive canary verificati.
- Test mirati per il segmento stock remoto e l'AssetKey grezzo: PASS.
- Gate pre-commit sui package Go modificati: build e vet PASS. La suite ampia `go test ./internal/capabilities/scripts/...` mantiene un fallimento indipendente in `TestOverlayPlanIgnoresCorruptEditorial_R18` (aspettativa `overlay_categories` disabilitato assente dal fixture); non è coinvolto dal fix AssetKey.

## EN

- Job PipelineGen: `job_1795898699004478739_ca74cfa1` — `SUCCEEDED`.
- Idempotency key registrata: `--timeout` (il primo submit usò un'opzione non supportata dal wrapper posizionale; lo stesso job è stato ripreso dopo il deploy pulito e verificato, senza submit duplicato).
- Final job Master: `job_dcb8f50300498104` — `SUCCEEDED`.
- Segment preparation Master: 2 frammenti locali (intro/overlay); le sorgenti stock sono rimaste sul percorso remoto.
- Script: 4.345 parole; titolo “Mike Tyson — origins, rise and reversal”.
- MP4: H.264/AAC, 1920×1080, 24 fps, 1.681,58 s, 409.724.739 byte.
- SHA-256 MP4: `f07f6728e449f3fec1cf8cf17dc93a540c8648c253af365eaacf11e62d176aeb`.
- Render intro localizzato: `scene-intro`, lingua `en`, asset `cliprender_6c2c93f91fbb895f365806e7`, SHA-256 `6c2c93f91fbb895f365806e7355d70bf12371bb77b35bb629a4cb610e0ec51a4` (riuso deterministico).
- Pubblicazione Drive: `published`, file ID `10Adw1SPhAaHz6J_1bP3Ft3pBOzRkj54W`.
- [Apri il video EN su Drive](https://drive.google.com/file/d/10Adw1SPhAaHz6J_1bP3Ft3pBOzRkj54W/view).

## IT

- Idempotency: `mike_tyson_stage0_2lang_v10_it_r2_803984c2_20261128T2104Z`.
- Job PipelineGen: `job_1795899859013967035_92b66478` — `SUCCEEDED`.
- Final job Master: `job_1b30569880736c51` — `SUCCEEDED`.
- Segment preparation Master: 2 frammenti locali (intro/overlay); le sorgenti stock sono rimaste sul percorso remoto.
- Script: 4.266 parole; titolo “Mike Tyson — origini, ascesa e svolta”.
- MP4: H.264/AAC, 1920×1080, 24 fps, 1.879,75 s, 457.818.701 byte.
- SHA-256 MP4: `347184d3575b391302713fc613afda0df692993218c744a4480a327c5283d0f2`.
- Render intro localizzato: `scene-intro`, lingua `it`, asset `cliprender_70e05b1e39c32b0385302a39`, SHA-256 `70e05b1e39c32b0385302a39f6af1f0a568308bca4804b28d763e6b78f284466`.
- Pubblicazione Drive: `published`, file ID `1vZxqUd959o9vOLvv9YlIYkEPFHupaVUP`.
- [Apri il video IT su Drive](https://drive.google.com/file/d/1vZxqUd959o9vOLvv9YlIYkEPFHupaVUP/view).

## Perimetro dei sottotitoli

I frame verificati mostrano il testo localizzato sull'intro EN e IT. Il contratto attuale mantiene i segmenti stock senza caption: `CompositeVideoScene` sostituisce il testo delle scene stock con un separatore invisibile (`internal/capabilities/scripts/finaljob/final_job_segment_identity.go`). Non è presente uno stream sottotitoli separato nel contenitore MP4. Se la certificazione richiede sottotitoli bruciati per tutta la narrazione, tale requisito resta fuori da questo Stage 0 e richiede un percorso di rendering/captioning per le scene stock.
