# Clip batch 2026-12-16

Stato: **completato** — 15/15 job `SUCCEEDED`, file caricati e indicizzati su Drive.

- Payload: `payloads/<gruppo>-<vid>.json`
- Output JSON editoriali: `output/<gruppo>-<vid>.json` (`clips`, `hook_clips`, `micro_clips`)
- Trascritti: `transcripts/<gruppo>/<vid>.json`
- Mappatura job: `jobs.json`; verifica: `python3 verify.py`
- Tutti i payload hanno `copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
- RAI `_L1Nv60gnJA`: tutti i segmenti max 15 s (`max_clip: 15`).
- Limiti: clip principali max 40 s, hook e micro max 15 s.

## Destinazioni e job

### RAI — `Clips/Saggezza/De Gennaro` (`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`)
| Video | Job | Segmenti | Cartella Drive |
|---|---|---|---|
| `_L1Nv60gnJA` | `job_1797407564341151796_d6dac97a` | 9 | `1uJ6MJeqTEbqPKwux_5ffdHhJVuWepKST` |

### Fredo Bang — `Rap/Fredo Bang` (`1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD`)
| Video | Job | Segmenti | Cartella Drive |
|---|---|---|---|
| `guH_BTLInOc` | `job_1797407560597249257_29765fca` | 9 | `1CtqQVGHcHljhLIDeaD6Zk3Ivxf1OSTia` |
| `T7A1yiy1p7k` | `job_1797407559580791265_ca1d386b` | 8 | `1_oPTE3KngxuLVnYmqaTPA7igo03_g0sz` |

### Yaya Mayweather — `Clips/Boxe/Yaya Mayweather` (`1oUoO6E4b-t2LVOzfMsmpPO4Aw6j16-9i`, nuova)
| Video | Job | Segmenti | Cartella Drive |
|---|---|---|---|
| `eaAHXmTPJEA` | `job_1797407565357251877_d67c5b38` | 10 | `1-hfqPYD8KAe3SyQNNDVbia9PBdi2il8n` |

### Poetik Flakko
| Video | Destinazione | Job | Segmenti | Cartella Drive |
|---|---|---|---|---|
| `fmdLjlYVD_Q` | `Rap/Sauca Walka` (`1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l`) | `job_1797407563328619922_f5c7a8f4` | 8 | `11yAfNI9P6HWqNEp_hlkiquP3GS9ESrfJ` |
| `TTnIBGOl43o` | `Rap/VladTvVsKevOnStage` (`16YmDZ_fwvX0sPcIq6dEgcobPOpZy71uW`) | `job_1797407562210104215_b132f210` | 9 | `1FXT557xWhKps0OXt2nI2U-VhuP7IIBGl` |

### Charleston White — `Rap/Charleston White` (`19nQpX4O7p6ScljDAFU3FOdqdbVTUk5MW`, nuova)
| Video | Job | Segmenti | Cartella Drive |
|---|---|---|---|
| `byG2_0gACAg` | `job_1797407557559791777_35d20f59` | 7 | `1etsjOvrY7uspxKstgAsxAY8PL557zT6D` |
| `QFMZCV7amM4` | `job_1797407556549078003_6ab7db65` | 7 | `1Ue8ZDb1QwpuERlnC66g9u_oIUy2YM9Xy` |
| `taY0baNAJxg` | `job_1797407558570042148_181c5077` | 8 | `1p_wlAF9LDJO850zBo7D0gRwePexsRUEM` |

### Floyd Mayweather Broke — `Clips/Boxe/Floyd Mayweather Broke` (`1AnjzfPZEVKGc70OuRPPpoUWqXQsv3_Fo`, nuova)
| Video | Job | Segmenti | Cartella Drive |
|---|---|---|---|
| `BTcjVlMhkn4` | `job_1797407551480617525_ad02fce9` | 11 | `1yVkCl295rnm0nBfdGuDVoEna6kkV2iQz` |
| `rPnwADbvdyo` | `job_1797407555524875340_572128e0` | 9 | `1mI1wBHdGrH107xNkrqPgcBka6bblVL7I` |
| `KTHUxAJPhqg` | `job_1797407554515586650_39386cf2` | 9 | `1lR_x7xoJr8lnjP6Edy-629CbztjsGhF8` |
| `BEzS8jPxOw0` | `job_1797407550470683801_443a9bff` | 10 | `18FXOuK_WzgyI5syLHYuoY8kKqnMePDJn` |
| `CQM2H2YUGW4` | `job_1797407552489191191_29a0796e` | 8 | `1DePmFvpNe_DYlEoYMtJ7R5lZXmgMeMAd` |
| `G1donS7Mo_8` | `job_1797407553506760980_b157318e` | 11 | `1LAf_ULscsupWKLAB8zjlkq5ehioVpld4` |

## Verifica

`python3 verify.py`: **TOTAL OK 15/15** — per ogni job `uploaded` = `indexed` = segmenti attesi, `failed=0`, `terminal=true`.

Conteggio file `20261216-clips-*` su Drive (drive-ls ricorsivo):
- broke 58/58, charleston 22/22, yaya 10/10, fredo 17/17, poetik Sauca Walka 8/8, poetik VladTvVsKevOnStage 9/9, rai 9/9.

`python3 verify_indexed.py`: **133/133 clip indicizzate e ricercabili** (`index_state=INDEXED` nell'inventario operator, `assembly_ready=true`, enumerazione `/api/media/search` per cartella = segmenti attesi).

## Note ed esclusioni

- I video senza trascritto disponibile (API trascritti HTTP 502: `ZRA20yMldxU`, `kDIZDyVOFmk`, `iPlslbUbxd8`, `w4pZWhvKz7g`; per Charleston restano esclusi anche i video lunghi senza trascritto) non sono stati processati.
- Per Yaya non è stata trovata un'intervista VladTV: usata l'intervista NoJumper `eaAHXmTPJEA`.
- Trascritti Charleston/Yaya/Fredo in parte auto-tradotti: riassunti mantenuti prudenti.
- Nessun commit/push eseguito.
