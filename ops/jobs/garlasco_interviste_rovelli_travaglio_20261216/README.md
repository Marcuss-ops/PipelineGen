# Garlasco — interviste Travaglio + TV 15/12/2026 — 20261216

Job per processare nuove interviste e video sul caso Garlasco richiesti il
16/12/2026: 7 interventi di Marco Travaglio su Garlasco (Accordi e Disaccordi,
Il Fatto Quotidiano, Otto e Mezzo) e 3 video TV del 15/12/2026 sull'indagato
perito Francesco De Stefano (TG La7, RaiNews, TG Thot 24).

Tutti i payload usano la policy copyright completa:
`copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
Per le interviste TV i clip sono sotto i 15 s (`max_clip: 14` nel builder),
gli hook sono <= 15 s e i microclip sono da 1 a 5 frasi (<= 10 s).

## Esito

- Fonti selezionate: 10 video YouTube (7 Travaglio + 3 TV).
- Video processati: 10. Segmenti unici caricati: 90 (50 clip + 17 hook + 23 micro).
- Job inviati: 10. Tutti `SUCCEEDED`.
- Cartelle Drive: 10 (`20261216-clips-<video_id>`), sotto
  `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`).
- Trascrizioni: 10/10 in italiano originale
  (`audit_transcripts.py`: 0 tradotte, 0 originali mancanti). 7 da sottotitoli
  YouTube (`it-orig` in cache), 3 da Whisper (`Sjd_Lm7CYpc`,
  `8UlZIU4-ycs`, `70WYk7CAedw`, che non hanno sottotitoli).
- Validazione payload: `0 violazioni`; copertura editoriale `OK` per tutti.
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=10`,
  `jobs_ok=10`, `segments_total=90`, `issues=0`; 10 cartelle e 10 inventari
  corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

## Video processati

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|
| `fM948-DVeQg` | 2026-05-10 | Il Fatto Quotidiano | Travaglio: "Chiara Poggi unica donna a essere uccisa due volte..." | 3:41 | 9 | `garlasco-fM948-DVeQg`: SUCCEEDED | `20261216-clips-fM948-DVeQg` (`1VXZbQdNI4b_idSdUI9aWl7Gi7h7YpdmO`) |
| `Sjd_Lm7CYpc` | 2026-05-13 | NOVE | Caso Garlasco, Travaglio esplode: "Un punto bassissimo dell'informazione" | 5:29 | 9 | `garlasco-Sjd_Lm7CYpc`: SUCCEEDED | `20261216-clips-Sjd_Lm7CYpc` (`11NuJvAvclAvhPjEt3G6GmqR0uTB8wtzc`) |
| `TftYdACwiSI` | 2026-05-26 | Il Fatto Quotidiano | Travaglio sulle balle dei media: "Sul caso Garlasco non sanno di cosa parlano" | 9:55 | 11 | `garlasco-TftYdACwiSI`: SUCCEEDED | `20261216-clips-TftYdACwiSI` (`1nFgviNlH68_Kp-cIRNPLVI-ziJWoJ3pb`) |
| `0anjtaDinTk` | 2025-05-26 | Il Fatto Quotidiano | "No al metodo Iene", Travaglio critica il processo mediatico | 3:28 | 9 | `garlasco-0anjtaDinTk`: SUCCEEDED | `20261216-clips-0anjtaDinTk` (`1wPp1OFKiDQeVFI6w9jA-1sGJdiuREpQm`) |
| `8UlZIU4-ycs` | 2026-05-13 | NOVE | Caso Garlasco: accuse demolite in studio | 6:57 | 11 | `garlasco-8UlZIU4-ycs`: SUCCEEDED | `20261216-clips-8UlZIU4-ycs` (`19uaHw-y76QkX5Nf2J9YLHc88sJoO49sV`) |
| `ZPcV8zyw_Os` | 2026-05-20 | Marco Travaglio | "Se Andrea Sempio fosse un politico" — Passaparola | 4:41 | 9 | `garlasco-ZPcV8zyw_Os`: SUCCEEDED | `20261216-clips-ZPcV8zyw_Os` (`1TI-_DVmKYOapAe9QN6J1gt1I7GKAkdD9`) |
| `GiFZe0Gm62E` | 2026-05-20 | Informiamo Blog | Freccero vs Travaglio e Magistratura su Garlasco — Otto e Mezzo | 11:24 | 11 | `garlasco-GiFZe0Gm62E`: SUCCEEDED | `20261216-clips-GiFZe0Gm62E` (`1agaofFRZsFOb3v6PaGm_ceqzKgBieHLU`) |
| `70WYk7CAedw` | 2026-12-15 | TG La7 | Esclusiva TG La7: De Stefano indagato a Milano | 1:35 | 7 | `garlasco-70WYk7CAedw`: SUCCEEDED | `20261216-clips-70WYk7CAedw` (`1ijXMi8w7jZ0emMdkIZlIQjfdOWlwLYaT`) |
| `MuOrF_s8g_o` | 2026-12-15 | RaiNews | Altre ombre sul caso Garlasco, indagato il perito dell'appello bis | 1:10 | 7 | `garlasco-MuOrF_s8g_o`: SUCCEEDED | `20261216-clips-MuOrF_s8g_o` (`14ncMGm1wm-RxC2ZJQDtIfciKVkdWSL99`) |
| `O1XIAoBAOpc` | 2026-12-15 | Le verità di Thot | Garlasco, indagato a Milano il perito De Stefano! La svolta sul DNA 2014 | 2:08 | 7 | `garlasco-O1XIAoBAOpc`: SUCCEEDED | `20261216-clips-O1XIAoBAOpc` (`1n6NXQ0iW1-zi2QhBCZGsCvt0DH1VKQrk`) |

## Nota su Rovelli

- Non esiste un'intervista di **Carlo Rovelli** sul caso Garlasco (Carlo
  Rovelli è un fisico). Il legale di Francesco De Stefano è l'avvocato
  **Patrizio Rovelli**.
- L'unica intervista di Patrizio Rovelli trovata è su **Mediaset Infinity**
  (`Verità Nascoste`, 15/12/2026, 78 s, video `F314706301016C09`). Non ne
  esiste copia su YouTube. La pipeline `/api/clips/process` accetta solo URL
  YouTube e la whitelist di download non include `mediasetinfinity.mediaset.it`;
  il video **non è stato processato**.

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/garlasco_interviste_rovelli_travaglio_20261216 --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_interviste_rovelli_travaglio_20261216
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/garlasco_interviste_rovelli_travaglio_20261216 \
  --sources ops/jobs/garlasco_interviste_rovelli_travaglio_20261216/sources.json \
  --drive --output-json ops/jobs/garlasco_interviste_rovelli_travaglio_20261216/verify-result.json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `10/10 originali`;
verifica `TOTAL jobs 10/10 segments=90 issues=0`.

Nessun commit/push eseguito.
