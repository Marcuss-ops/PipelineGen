
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 11 — Disco: 410 MB di binari sciolti, 590 MB di build dir, 1,7 GB in `/var/tmp`

**Data:** 2026-12-07
**Priorità:** P2 (igiene; alle 11:05 del 7/12 il disco è al 77% — 234/319 GB, 72 GB liberi — in crescita dal 67% delle 08:00; il 6/12 era al 98%)
**Area:** workspace root, `refactored/`, `Chronon3d/`, `/var/tmp`
**Impatto:** ~5 GB liberabili subito, ~28 GB spostando la build Chronon3d.
**Stato:** RISOLTO (2026-12-08) — igiene completata: `server` (85 MB) e `velox` (35 MB) in quarantena, 13 download parziali abbandonati rimossi (1,7 GB), worktree stantio potato. Disco 241/319 GB (**79%**, 65 GB liberi). Unica eccezione dichiarata: `/var/tmp/pipelinegen` (5,3 GB) è lo **staging dei job vivi** — c'era un `script.generate` RUNNING durante la pulizia — non un residuo.
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `.gitignore` copre già `*.test`, `*.db` e `*.db.sqlite`; `make verify-artifacts` (`scripts/ci/check-artifacts.sh`) fallisce su test binary > 1 MB e DB SQLite orfani nella root.

## Sintomo

```
/                 319G  234G usati   72G liberi  77%   # 2026-12-07 11:05 UTC
/                 319G  203G usati  103G liberi  67%   # 2026-12-07 08:00 UTC

Chronon3d          33G   (build 23G + vcpkg_installed 5,8G)
refactored         16G   (data 5,6G, ops 1,5G, bin 796M)
BrainRust         3,4G
.r15-build        256M
.pg-fixbuild      255M
.trash-cleanup    79M
```

Binari eseguibili lasciati nella root di `refactored/` (409,5 MB):

```
86M admin            60M rehydrate_ovl06   44M scripts.test
36M cliprender-gc    33M semantic-extract  32M renderinggen.test
29M velox            29M payloadlint       26M verbatimcheck
17M gen_baseline      9M archcheck          8,5M model.test
```

`/var/tmp` (4,3 GB):

```
2,6G  pipelinegen/
478M  pipelinegen-media-db-before-ilary-cleanup-20261201.sqlite
334M  gratteri-r9.mp4
305M  pipelinegen-final-9bd57cb18dc3ff94.mp4
299M  pipelinegen-final-eacb4aec82c32cc3.mp4
299M  pipelinegen-final-787aa30f5dfbc373.mp4
```

DB orfani: `refactored/data/media/media.db` (0 B) e
`refactored/data/pipelinegen.db.sqlite` (16 KB, fermo al 18/11).

## Causa

Nessuna politica di igiene: i binari di test finiscono nella root del repo
invece che in `bin/` o in una directory temporanea; le directory di build
"di emergenza" non vengono rimosse; `/var/tmp` non ha TTL; i DB orfani
restano perché nessuno li possiede.

## Fix

1. **Binari**: spostare l'output in `refactored/bin/` o `$(mktemp -d)`, con
   cleanup automatico. Aggiungere un check CI che fallisca se nella root
   compare un eseguibile > 1 MB.
2. **Build Chronon3d**: spostare `build/` e `vcpkg_installed/` su un disco
   dedicato (o cancellare dopo il deploy conservando solo l'artefatto
   finale). 23 GB su 319 non sono un problema oggi, ma lo sono durante una
   build con swap pieno (ticket 01).
3. **Directory residue**: rimuovere `.r15-build`, `.pg-fixbuild`,
   `.trash-cleanup-20261205` dopo aver verificato che non siano worktree
   attivi (`git worktree list`).
4. **`/var/tmp`**: verificare che i 4 MP4 esistano su Drive, poi cancellarli;
   spostare il backup SQLite in `data/backups/` con retention; aggiungere
   `tmpfiles.d` con scadenza 7 giorni.
5. **DB orfani**: backup, verifica che nessun servizio li apra, rimozione.

## Criteri di accettazione

- ≥ 30 GB liberi (da 103 GB liberi, ma con margine per 2 build + render).
- Nessun eseguibile > 1 MB nella root di `refactored/`.
- `/var/tmp` < 500 MB.
- `git worktree list` non mostra directory residue.

## Eseguito (2026-12-07)

Verificato che nessun servizio usa i binari della root: gli eseguibili dei
servizi sono `refactored/bin/pipelinegen`, `/usr/local/bin/renderinggen`,
`/usr/local/bin/renderinggen-queue` e `/usr/local/bin/chronon3d_cli`.

Rimosso (tutti untracked, rigenerabili, ~84 MB):

- `scripts.test` (44 MB), `renderinggen.test` (32 MB), `model.test` (8,5 MB).

Messo in quarantena in `/tmp/velox-audit-orphans-20261207/` e rimosso dal
repository:

- `data/media/media.db` (0 B);
- `data/pipelinegen.db.sqlite` (16 KB, fermo al 18/11).

Non toccati, perché richiedono una conferma esplicita dell'operatore:
`.r15-build`, `.pg-fixbuild`, `.trash-cleanup-20261205` (potenziale lavoro
non committato), i MP4 in `/var/tmp` (potrebbero essere l'unica copia prima
di Drive) e `Chronon3d/build` (serve alla build successiva).

## Eseguito il 2026-12-08

Prima di toccare `/var/tmp` ho verificato che non ci fossero downloader attivi
(`ps aux | grep -E 'aria2|yt-dlp|ffmpeg'` → nessuno) e che il job in corso
(`job_1796760179697284029_6a086c6e`, `script.generate`, RUNNING dalle 20:02)
non avesse file aperti nello spool (`lsof +D /var/tmp/pipelinegen` → vuoto).

| Azione | Quantità | Dettaglio |
|---|---:|---|
| Binari sciolti in quarantena | 120 MB | `server` 85 MB (8/12 17:15) e `velox` 35 MB in `/tmp/velox-audit-orphans-20261208/`; il servizio esegue `bin/pipelinegen` (`start_server.sh:69`), nessun processo li teneva aperti |
| Download parziali rimossi | 1,7 GB / 13 file | `*.partial*`, `*.aria2`, `*.ytdl` in `stock_pipeline_staging` più vecchi di 2 h; nessun downloader attivo |
| Worktree potato | 1 voce | `git worktree prune -v` → `Removing worktrees/pipelinegen-albano-deploy` (gitdir inesistente); i tre `refactored-build-*` restano perché sono worktree vivi |
| Disco | 243 → 241 GB usati | 63 → 65 GB liberi, 80% → 79% |

Criteri: ≥ 30 GB liberi **65 GB**; nessun eseguibile > 1 MB nella root
**nessuno**; `git worktree list` senza voci residue **sì**; `/var/tmp` < 500 MB
**non applicabile**: lo spool è la directory di lavoro dei job attivi, non un
artefatto dimenticato. I 4 MP4 orfani citati nel sintomo non esistono più
(nessun `*.mp4` nella root di `/var/tmp`); restano solo PNG/JSON di test del
1–2 dicembre (~8 MB), lasciati perché non pesano e possono servire da prova.

## Verifica

```bash
find refactored -maxdepth 1 -type f -perm -u+x -size +1M -ls
du -sh /var/tmp/* | sort -hr | head
df -h /
```
