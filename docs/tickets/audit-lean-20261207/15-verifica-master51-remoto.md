# 15 — Verificare il DB del Master 51 (8,39 GB, 676 quarantena, 1.406 FK)

**Data:** 2026-12-07
**Priorità:** P3 (verifica, non remediation)
**Area:** Master 51 (`51.91.11.36`; `77.93.152.122` è il Producer 77, non il Master), SQLite degli asset
**Impatto:** se confermati, sono un rischio di integrità per la risoluzione
asset e per lo spazio.
**Stato:** VERIFICA — BLOCKED, ma il blocco è cambiato: il Master **è** raggiungibile da questo host (HTTPS `https://veloxmanager.duckdns.org/health` → 200; porta 22 aperta su `51.91.11.36`), manca però una credenziale SSH (`root@51.91.11.36: Permission denied (publickey,password)`), quindi non posso copiare il DB né leggere le tre cifre. L'affermazione precedente ("non raggiungibile") era sbagliata; anche l'IP `77.93.152.122` era sbagliato: è il Producer 77 locale, non il Master 51.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Affermazioni da verificare

L'audit riporta:

- DB SQLite da **8,39 GB**;
- **676** asset `QUARANTINED`;
- **8.362** asset `DELETED`;
- **1.406** violazioni di `PRAGMA foreign_key_check`.

Non le ho potute verificare: il Master non è raggiungibile da questo host e
non esiste una copia locale del suo DB. Non vanno usate come fatto finché non
c'è un output.

## Verifica (sola lettura, su una copia)

Non eseguire `foreign_key_check` su un DB live sotto carico: può bloccare.
Copiare il file (o usare uno snapshot) e lavorare sulla copia.

```bash
# sul Master, in sola lettura
sqlite3 /path/master.db "PRAGMA integrity_check;"
sqlite3 /path/master.db "PRAGMA foreign_key_check;" | wc -l
sqlite3 /path/master.db "SELECT status, count(*) FROM assets GROUP BY 1;"
sqlite3 /path/master.db "SELECT count(*) FROM assets WHERE status='QUARANTINED';"
sqlite3 /path/master.db "SELECT count(*) FROM assets WHERE status='DELETED';"
sqlite3 /path/master.db "VACUUM INTO '/tmp/master-compact.db';"
ls -lh /path/master.db /tmp/master-compact.db
```

Raccogliere anche:

- età dell'asset quarantenato più vecchio e motivo (`quarantine_reason`);
- quanti `DELETED` hanno ancora blob/file referenziati;
- quali FK violano e con quali tabelle;
- spazio recuperabile con `VACUUM`.

## Criteri di accettazione

- Un report con i numeri reali, allegato a questo ticket.
- Se i numeri sono confermati: aprire un ticket di remediation separato
  (revisione quarantena, cleanup FK, compattazione) con la priorità decisa
  sui dati.
- Se non sono confermati: chiudere questo ticket come "audit claim non
  riprodotto" e correggere l'indice.

## Note

La verifica è a basso rischio ma richiede accesso al Master. Non toccare
asset `QUARANTINED` o `DELETED` senza un piano di ripristino: la quarantena
potrebbe essere l'unica copia di un asset.
