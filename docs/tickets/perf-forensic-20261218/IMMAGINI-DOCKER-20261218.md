# Immagini Docker locali — 2026-12-18

Build locali della working tree PipelineGen (`a5732619553dc368f80a7ab2f12b3d208a4c7d39-dirty`) e del checkout RenderingGen (`9ac21c12d19d697842617a5570d88a424facc3b2`). Le immagini PipelineGen server, worker e admin sono state ricostruite dopo le correzioni alla richiesta on-demand e il registro `NO_SPEECH`. Non sono state pubblicate su un registry e non sono state distribuite. Gli ID sono digest locali Docker.

| Servizio | Tag | Digest |
| --- | --- | --- |
| PipelineGen server | `pipelinegen:perf-20261218` | `sha256:549122ee9cfc41d33810fe249a5ad92fcd66470df30333d1617595a37a67c13f` |
| PipelineGen worker | `pipelinegen-worker:perf-20261218` | `sha256:c1098aa69facb77aee6b5a9549441b84f90dfe9498ea8c50358d983dd042facf` |
| PipelineGen admin | `pipelinegen-admin:perf-20261218` | `sha256:b8fb1129846f5667e3eef9ae8825a19062ee04b2cab0fc302b071b47bc4b8708` |
| RenderingGen worker | `renderinggen-worker:perf-20261218` | `sha256:1dd2180fd3c2bf1f540b60dfaea52269090c25c07e7ea0f387ae9f9b6fea9ed7` |
| RenderingGen queue | `renderinggen-queue:perf-20261218` | `sha256:677171856c461ca14c08a9ca241d57f23908a5c7cd0c7c77a328cabe9e08506a` |
| RenderingGen objectstore | `renderinggen-objectstore:perf-20261218` | `sha256:a31d73c1f80ebaf4fba3e4a4ec64d66f15ccc8d6009a95257b27c2bb8a8fa321` |

## Verifiche eseguite

- PipelineGen server: avvio `--help` e controllo isolato di `ffmpeg`, `ffprobe`, del probe `field_order=progressive` sul fixture e del binario `pipelinegen-muscles`.
- PipelineGen worker: avvio `--help`; nel virtualenv dell'immagine `ctranslate2 4.8.1` e PyAV `17.1.0` importano correttamente. Con `--gpus all`, CTranslate2 rileva un device CUDA.
- PipelineGen admin: il registry dei comandi si avvia e stampa l'elenco; l'admin non implementa `--help` e restituisce codice 1 senza un comando.
- RenderingGen worker: avvio `chronon3d_cli --help`, presenza CLI/ffprobe e nessuna dipendenza dinamica mancante; queue e objectstore avviano il rispettivo `--help`.
- RenderingGen worker con GPU: il container vede l'NVIDIA RTX A4000, 16.376 MiB e l'encoder NVENC.

RenderingGen worker usa la dipendenza Chronon3d runtime già fissata nel suo Dockerfile (`chronon3d-runtime:0.1.0`); non è stata creata una nuova immagine Chronon3d né aggiornata quella base. Il controllo Vulkan negativo è quindi valido anche per la combinazione worker/base effettivamente costruita.

## Blocco Vulkan da risolvere

`chronon3d_cli doctor --deep` termina `NOT READY`; il render smoke Vulkan fallisce con `vkCreateInstance`, `VkResult=-9` (`VK_ERROR_INCOMPATIBLE_DRIVER`). Il loader trova `/etc/vulkan/icd.d/nvidia_icd.json`, ma segnala di non riuscire a risolvere `vkCreateInstance` tramite `vk_icdGetInstanceProcAddr` della libreria ICD NVIDIA. Impostare `NVIDIA_DRIVER_CAPABILITIES=all` non cambia l'esito. Quindi l'immagine RenderingGen è compilata, ma il backend Chronon/Vulkan non è certificato su questo host e l'immagine non va considerata pronta per il rendering di produzione.

Log diagnostici locali: `/tmp/velox-chronon-image-doctor-deep.log`, `/tmp/velox-vulkan-loader.log`, `/tmp/velox-chronon-render-smoke.log`. Le immagini sono state provate con rete disabilitata; non sono stati scaricati modelli.
