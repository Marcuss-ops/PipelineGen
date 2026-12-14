# 08 — Submit rifiutato: "il server non è pronto"

## Cosa è successo

Due volte `submit-and-poll.sh` ha rifiutato la consegna prima ancora di
inviare il payload:

```
preflight: revision drift server=263be3485 checkout=61fdbe67adc8 accettato
solo con /ready 200; il server non è pronto (dirty build o handoff final job
assente)
```

Orari: 2026-12-13 18:36Z (snitched-on-himself `-v3`) e 19:17Z
(raid-traphouse-life `-v6`).

## Cosa ho verificato

Lo stesso minuto, a mano:

```
$ curl -o /dev/null -w "%{http_code}\n" "$VELOX_BASE_URL/ready"
200
$ systemctl is-active pipelinegen
active
```

Il server era attivo e `/ready` rispondeva 200. Il messaggio arriva solo
quando il controllo interno del wrapper trova anche un *revision drift*
(build `263be3485` sul server contro checkout locale `61fdbe67adc8`), e in
quel caso esige `/ready` 200 nello stesso istante del controllo.

## Effetto

Nessun job creato, nessun lavoro perso, ma il submit va rilanciato a mano. In
entrambi i casi il secondo tentativo è passato e il job è andato a buon fine
(`job_1797186990916351334_c6ec131e`, `job_1797191153230963820_c0ccf8b1`).

## Fix proposto

- Ripetere il controllo `/ready` per 30-60 s prima di rifiutare, invece di una
  sola chiamata.
- Se il drift c'è ma `/ready` è 200, stampare un warning e proseguire: il
  server sta già girando con quella build.
- Distinguere nel messaggio "server non pronto" da "revision drift": oggi la
  stessa riga copre due cause diverse.
