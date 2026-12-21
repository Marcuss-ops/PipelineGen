# SG-31 · P0 · Impedire pubblicazione degli intermedi

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

221 MP4 e 13 cartelle sono dati riportati, senza inventario verificato. [localizedRenderSkipsDrive](../../../internal/capabilities/scripts/artifact_checkpoint_resume.go#L107-L113) dipende da finalJob e [OBJECTSTORE_PUBLIC_URL](../../../internal/capabilities/scripts/finaljob/final_job_objectstore.go#L373-L375). Una stringa non vuota non prova accessibilità. Verificare anche i job clip autonomi, che possono seguire un percorso diverso.

1. Tracciare per ogni figlio parent_job_id, ruolo intermedio/finale e destinazione, inclusi retry e recovery. Propagare una politica esplicita solo finale dal padre. Separare destinazione del finale da archiviazione tecnica delle clip.
2. Verificare prima del TTS raggiungibilità dal Master, persistenza, disponibilità dei riferimenti ed autorizzazioni Object Store. Se indisponibile fermare il piano solo finale prima dei costi. Mai passare implicitamente a Drive per i figli.
3. Impedire risoluzione cartelle e upload Drive sia in esecuzione sia in recupero intermedio. Conservare file certificati fino a conferma finale. Mantenere invariato il comportamento dei job autonomi che richiedono esplicitamente la pubblicazione.
4. Test con client Drive spia su render nuovo, cache, ripresa e figli indipendenti. Zero creazioni di file e cartelle intermedie, un solo finale. Verificare eventuali riferimenti a file nel cestino prima del riuso. Non eseguire pulizie automatiche basate sul nome.
