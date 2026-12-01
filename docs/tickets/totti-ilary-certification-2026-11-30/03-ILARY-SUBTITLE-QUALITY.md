# Traduzione EN non fedele per la clip Ilary da 59 secondi

**Stato:** CHIUSO PER QUESTA PROVA — asset escluso  
**Priorità:** P0 per il job 001  
**Rilevato:** 2026-11-30

## Evidenza

Job `job_1796073341799752469_076787d4`, clip `yt_rLccejx00HA_0_59_v1`, traccia EN `READY`, provider `argos`, origine dichiarata `it`:

- Il testo inglese contiene frasi deformate come `vicizia`, `sapota` e `I'll kill you`.
- Il file `/var/tmp/pipelinegen/localization/yt_rLccejx00HA_0_59_v1.en.ass` conferma che gli errori sono impressi nei cue, non soltanto presenti nei metadati.
- Il transcript italiano Whisper contiene a monte parole chiaramente corrotte (`dango`, `vicizia`, `sapota`, passaggi incompleti). La traduzione target non è quindi accettabile per il video di certificazione.

## Impatto

Il renderer e il burn funzionano, ma il criterio P0 “sottotitoli inglesi corrispondenti al parlato” fallisce per questa clip. Job 001 EN resta FAIL; non avviare il job ES né proseguire alla generazione delle cinque scene.

## Correzione applicata

Il candidato `yt_rLccejx00HA_15_28_v1` è stato provato nel job `job_1796073833866018347_e34894d9`, ma ha conservato errori nel testo sorgente e nei cue inglesi; non è stato promosso. Il job EN accettato `job_1796074010492364881_bf9eb7d1` usa due clip Totti, `yt_J7GpwFrGsiU_0_13_v1` e `yt_J7GpwFrGsiU_4907_4953_v1`, entrambe con parlato italiano e cue inglesi verificati a schermo.

Le clip Ilary escluse non fanno parte della prova EN/ES corrente. Il problema della loro trascrizione resta registrato per un uso futuro; nessuna traccia canonicale è stata modificata.
