# PERF-GPU-01 · P1 · Misurare NVENC e rimuovere soltanto le codifiche superflue

21 dicembre 2026 · Aperto

[Il taglio stock](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/platform/media/rustexec/video_processor_cut.go#L28) impone libx264 alle nuove codifiche. [Il preparatore](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/platform/media/finaljob/segment_prepare.go#L274) blocca la policy canonica. [RenderingGen 9e411378](https://github.com/Marcuss-ops/RenderingGen/commit/9e41137880f68730a051f7be0c485efc5b4d7775) esclude il campo RequiredExtradataSHA256 dal JSON Chronon v2. Questo da solo non documenta quante conversioni avvengano. Una lettura GPU a riposo e il preset p1 non misurano il massimo.

## Procedura

1. Prima del test assicurare readiness dei daemon e stabilità SG-32. Riprodurre una clip breve, una lunga e un episodio misto con effetti, font e sottotitoli identici. Registrare separatamente cache calda e fredda, numero di frame, durata, tempo in coda, utilizzo encoder e decoder, VRAM, CPU, I/O e crash durante il lavoro.
2. Per ogni posizione rilevare origine, profilo richiesto, hash extradata effettivo dopo render, cache e preparazione, modalità copia o encode, motivo e durata. Contare i passaggi reali anche dentro i processi persistenti. Una copia o un remux non vanno conteggiati come encode.
3. Per piani misti conservare il profilo comune. Se esiste già un frammento certificato compatibile e la finestra è valida usare la copia. Se si misura NVENC seguito da x264 valutare un'uscita diretta dal compositore verso una sola codifica canonica, includendo nel test le copie GPU–CPU. Se non supportata mantenerla come esperimento separato. Per un piano interamente nativo abilitare solo dopo negoziazione con il Master e verifica di tutti i frammenti, incluse intro, outro e cache. Non allargare semplicemente la lista degli hash.
4. Tenere una corsia come controllo. Solo dopo stabilità confrontare due corsie in ambiente isolato con lo stesso lavoro totale. Misurare fps aggregati come frame utili divisi per tempo reale del batch e video consegnati per ora. Non sommare fps di prove separate. Conservare p1 come riferimento e provare modifiche alle mappe solo se incidono realmente.
5. Verificare decodifica integrale del campione, giunzioni, timestamp, durata audio, sincronismo, qualità visiva, sottotitoli al massimo su due righe, stroke, shadow e una sola consegna. Arrestare la prova al primo crash o errore di certificazione. Tornare a una corsia e al profilo precedente senza invalidare gli artefatti compatibili.

## Accettazione

Promuovere la configurazione con più output validi per ora e latenza p90 entro il budget concordato. Nessuna regressione qualitativa, nessun crash, nessuna ricodifica priva di motivazione. Confrontare anche il costo di eventuali varianti stock prima di introdurle.
