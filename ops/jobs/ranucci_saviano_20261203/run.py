#!/usr/bin/env python3
"""Saviano / Ranucci — 5 video YouTube, clip + hook verso Drive/Ranucci.

Un POST /api/clips/process per video, ognuno pubblicato nella propria
sottocartella dentro la cartella Drive "Ranucci":

  Saggezza/Ranucci/18NBP_I8weV1Fd6zaHC4P7F7GSzxS5PnF
    ├─ soWZQSk55Ws - Saviano Ranucci Ep.1
    ├─ 4y6l6w7pCF0 - Saviano Ranucci Ep.2
    ├─ 4F_YorXCjYA - Saviano Ranucci diretta
    ├─ cQvftrnC5fg - Saviano Ranucci Ep.3
    └─ bsxRxVJRnOI - Lavitola Tg1

Contratto (internal/capabilities/youtube/dto/types.go):
  * destination annidato sotto `destination`;
  * `destination.folder_id` + `create_subfolder:false` pubblica flat
    nella sottocartella gia' creata (una cartella per video);
  * clip id deterministici (yt_<videoID>_<startSec>_<endSec>_v1) → il
    re-run fa UPSERT, non duplica.

Usage (token iniettato da scripts/with-velox-auth):
  scripts/with-velox-auth python3 ops/jobs/ranucci_saviano_20261203/run.py
  ... --source ep1|ep2|diretta|ep3|tg1
  ... --build-only
  ... --no-wait
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
JOB_DIR = Path(__file__).resolve().parent
RANUCCI_FOLDER_ID = "18NBP_I8weV1Fd6zaHC4P7F7GSzxS5PnF"

# (start, end, topic, vector_description, summary)
SOURCES = [
    {
        "slug": "ep1",
        "id": "soWZQSk55Ws",
        "title": "Attentato Ranucci: chi sono i 5 che hanno piazzato la bomba (Ep.1)",
        "folder_name": "soWZQSk55Ws - Saviano Ranucci Ep.1",
        "clips": [
            ("00:00", "00:46", "Il paradosso del migliore amico mandante",
             "Attentato giornalista Procura Roma bomba migliore amico 300 pagine atti giudiziari Onir faccendiere",
             "Saviano apre l'inchiesta svelando il paradosso giudiziario: una bomba piazzata sotto casa di un giornalista 'per il suo bene' da chi si definisce il suo migliore amico."),
            ("02:40", "03:23", "L'esplosione a Torvaianica",
             "Torvaianica viale Po 16 ottobre 2025 scorta 21:40 esplosione 22:17 Sigfrido Ranucci Opel Adam Ford Ka",
             "Mezz'ora dopo il rientro a casa di Ranucci e l'uscita della scorta, l'ordigno esplode devastando le due auto parcheggiate davanti al cancello."),
            ("04:47", "05:47", "La strage sfiorata per gli impianti GPL",
             "Gelatina da cava nitroglicerina scaduta impianto GPL serbatoio gas caso fortuito giudice lamiera",
             "Il commando usa dinamite instabile degli anni '90 ignorando che le auto bersaglio siano a GPL: solo lo spessore della lamiera evita l'esplosione dei serbatoi."),
            ("08:06", "09:05", "Il testimone sedicenne esperto di motori",
             "Testimone sedicenne Gabriele Lorenzo panchina Fiat 500X nera caserma Carabinieri Torvaianica",
             "Un ragazzo di 16 anni seduto su una panchina vicino al luogo dell'esplosione riconosce al buio il modello esatto dell'auto in fuga: una Fiat 500X nera."),
            ("09:25", "10:22", "La trappola dei 'targatori' dell'Antimafia",
             "Stradale Pontina telecamere targatori DDA Roma narcotraffico lettura targhe andata ritorno",
             "La Fiat 500X viene immortalata all'andata e al ritorno dai lettori targa installati dalla DDA sulla Pontina per un'altra indagine sul narcotraffico."),
            ("12:17", "13:17", "Il panico del noleggiatore intercettato",
             "Carmine Colucci Garibaldi Mandarent Baiano intercettazione DDA contratto falso padre di Pellegrino",
             "Intercettato mentre tenta di coprire il noleggio senza contratto con un prestanome, Carmine Colucci si tradisce nominando 'il padre di Pellegrino'."),
            ("15:49", "16:49", "Antonio Passariello e i 'servizi' su commissione",
             "Antonio Passariello O Zio Cicciano intercettazione servizio su commissione Milano gambizzazione telecamere",
             "Il bombarolo Antonio Passariello rivendica nelle intercettazioni le sue trasferte criminali a pagamento e spiega come eludere le telecamere vestendo di nero."),
            ("18:52", "19:51", "Il segno della croce dell'autista e la paga per il carcere",
             "Saverio Mutone autista telecamera nascosta auto segno della croce 30 anni carcere soldi sulla libertà",
             "Ripreso da una microcamera in auto, l'autista Saverio Mutone si fa il segno della croce mettendo in conto trent'anni di cella in cambio del mantenimento per la famiglia."),
            ("25:43", "26:43", "La rabbia del boss per il 'lavoro a nero'",
             "Salvatore Cava Totore camorrista spaccio subordinazione lavoro a nero Roma DDA",
             "Il ras della droga Salvatore Cava va su tutte le furie scoprendo dai giornali l'attentato eseguito dai suoi spacciatori all'insaputa del clan."),
            ("32:01", "32:52", "La confessione in auto con Davide Netti",
             "Antonio Passariello Davide Netti intercettazione auto Google Ranucci due ore a guardare una mano lava l'altra",
             "Passariello commenta le notizie dell'attentato in auto ammettendo l'appostamento di due ore e confermando di aver agito per conto di un committente."),
            ("33:30", "34:04", "Il contatto romano tramite una relazione",
             "Passariello Federica RaiPlay video bomba 20 anni carcere contatto Roma relazione bella romana",
             "Guardando il servizio sull'attentato in auto con una ragazza, Passariello rivela di essere stato agganciato a Roma tramite una relazione sentimentale."),
        ],
        "hooks": [
            ("00:32", "00:46", "La bomba piazzata dal migliore amico",
             "Procura Roma bomba giornalista per il suo bene migliore amico",
             "Il paradosso centrale: una bomba messa sotto casa di un giornalista 'per il suo bene' dal suo migliore amico."),
            ("05:39", "05:47", "Il confine tra teatro e strage",
             "Confine cattivo teatro strage spessore lamiera GPL",
             "Solo lo spessore della lamiera di un serbatoio GPL ha separato un'intimidazione da una strage."),
            ("08:06", "08:19", "Incastro da un sedicenne esperto di auto",
             "Testimone sedicenne Gabriele Fiat 500X Carabinieri",
             "L'imprevisto decisivo: un ragazzo di 16 anni riconosce al buio il modello esatto della Fiat 500X in fuga."),
            ("10:04", "10:15", "Sotto le telecamere dell'Antimafia",
             "Attentatori telecamere Antimafia DDA andata ritorno Pontina",
             "Gli attentatori passano due volte sotto i lettori targa della DDA piazzati per un'inchiesta sul narcotraffico."),
            ("19:00", "19:13", "Il segno della croce prima di 30 anni di cella",
             "Telecamera nascosta auto segno della croce Saverio Mutone 30 anni",
             "La microcamera riprende l'autista farsi il segno della croce rassegnato a scontare trent'anni di carcere."),
            ("31:44", "31:58", "Appalto criminale al massimo ribasso",
             "Mandante avvertimento teatrale esecutori strage appalto massimo ribasso roulette russa",
             "Il mandante chiedeva un avvertimento teatrale, ma gli esecutori dilettanti hanno innescato una roulette russa."),
            ("32:19", "32:32", "La confessione cinica in auto",
             "Passariello macchine saltate figlia Ranucci due ore a guardare",
             "Il bombarolo commenta ridendo l'esplosione ammettendo di essere stato due ore ad osservare la scena."),
        ],
    },
    {
        "slug": "ep2",
        "id": "4y6l6w7pCF0",
        "title": "Bomba Ranucci, la camorra fa la spia: non siamo stati noi! (ep.2)",
        "folder_name": "4y6l6w7pCF0 - Saviano Ranucci Ep.2",
        "clips": [
            ("01:22", "02:22", "L'autoaccusa in diretta davanti alle microspie",
             "Microspie Avella Pellegrino Marica Mutone trasmissione Giletti anticipazioni Fiat 500 nera autoaccusa",
             "Dopo le anticipazioni TV di Massimo Giletti, le microspie in casa di Pellegrino e Marica registrano la banda che si autoaccusa ricordando il colore della Fiat 500 usata per l'attentato."),
            ("06:20", "07:20", "L'email 'Regalo di Pasqua' con cui la camorra fa la spia",
             "6 aprile 2026 email anonima Regalo di Pasqua PM Villani camorra delazione rione Gescal Cicciano Antonio Luca",
             "Un'email anonima recapitata al PM Villani consegna nomi e dettagli degli esecutori, segnando la dissociazione formale della camorra dall'attentato a Ranucci."),
            ("08:06", "09:04", "Il doppio gioco di Davide Netti e la falsa pista del clan Moccia",
             "Davide Netti delazione procura codice d'onore depistaggio clan Moccia Afragola regia occulta",
             "Gli inquirenti identificano in Davide Netti l'autore della mail: un regolamento di conti per il lavoro non autorizzato che tenta pero' di depistare le indagini verso il clan Moccia."),
            ("12:11", "13:11", "Il welfare criminale e il copione falso dell'albanese di Ostia",
             "Welfare criminale fuga pagata Spagna 200 euro giorno schede telefoniche avvocato copione albanese Ostia",
             "Dall'alto arriva un pacchetto di protezione completo - fuga all'estero, schede usa e getta e una falsa confessione su un albanese di Ostia - studiato per coprire i mandanti."),
            ("15:30", "16:27", "Il rifiuto di Mutone di 'buttare merda' su Sigfrido Ranucci",
             "Saverio Mutone intercettazione rifiuto vacanza Spagna condizione buttare merda Sigfrido Ranucci delegittimazione",
             "L'autista Saverio Mutone svela di aver rifiutato la fuga pagata in Spagna perche' i mandanti pretendevano in cambio che screditasse pubblicamente 'Sig'."),
            ("17:04", "18:02", "Il messaggio dall'Africa di O'Nir e la scelta dell'avvocato Cola",
             "15 aprile messaggio Africa O'Nir il nero avvocato Sergio Cola Napoli Mario Fabrocino spese legali",
             "Un messaggio inviato dall'Africa da tale 'O'Nir' ordina alla banda di rivolgersi al noto penalista napoletano Sergio Cola, assicurando che la parcella verra' saldata dal livello superiore."),
            ("19:44", "20:44", "La svolta investigativa: l'avvocato Cola porta a Valter Lavitola",
             "Studio legale Cola San Giuseppe Vesuviano Alleanza Nazionale difensore storico Valter Lavitola collegamento mandante",
             "Analizzando lo studio legale indicato al commando, gli investigatori individuano il filo rosso con un cliente storico dell'avvocato Cola: il faccendiere Valter Lavitola."),
            ("21:28", "22:23", "L'errore all'arresto e l'identikit di Clesio Tavares Gomez (O'Nir)",
             "30 giugno 2026 arresti Pellegrino D'Avino sussurro avvisa Gomez Clesio Tavares Gomez Camerun O'Nir Cicciano",
             "Mentre viene ammanettato, Pellegrino sussurra alla compagna di avvisare 'Gomez', confermando il ruolo di intermediario del camerunense Clesio Tavares Gomez."),
            ("25:26", "26:25", "Lo sfogo della compagna di O'Nir e il ristorante Cefalù Bistrot",
             "Spyware telefono Gelsomina sfogo Walter Lavitola piantagioni mangrovie Cefalù srl Cefalù Bistrot Monteverde",
             "Intercettata mentre litiga con il compagno fuggito in Camerun, Gelsomina minaccia di chiamare il datore di lavoro 'Walter', portando all'utenza del ristorante Cefalù Bistrot di Lavitola."),
            ("28:02", "29:00", "Dal carcere di Secondigliano alle 72 telefonate con Ranucci",
             "Carcere Secondigliano 2015 2016 Valter Lavitola Clesio Gomez factotum 72 telefonate Sigfrido Ranucci amicizia",
             "Lavitola e Gomez si sono conosciuti in cella a Secondigliano nel 2015; allo stesso tempo, i tabulati documentano 72 telefonate e una stretta frequentazione tra Lavitola e Ranucci."),
            ("30:18", "31:14", "La piramide dell'attentato e il progetto 'Ranucci Premier'",
             "Piramide attentato manovalanza O'Nir Valter Lavitola indirizzo casa Ranucci chat progetto Ranucci Premier sondaggio",
             "Saviano ricompone l'intera piramide fino al miglior amico della vittima, anticipando il movente nascosto in una chat sul progetto politico 'Ranucci Premier'."),
        ],
        "hooks": [
            ("01:57", "02:11", "L'autoaccusa davanti alle microspie",
             "Microspie dialogo Pellegrino Marica Mutone Fiat 500 nera",
             "In 14 secondi di dialogo sotto microspia, tre membri della banda si tradiscono ricordando il colore dell'auto dell'attentato."),
            ("06:46", "07:01", "La camorra scrive al PM per vendersi il bombarolo",
             "Email PM Villani camorra vende esecutore bomba casa Ranucci",
             "Il testo choc dell'email anonima con cui la camorra consegna ai magistrati l'autore dell'attentato."),
            ("07:24", "07:39", "La presa di distanza dei clan",
             "Camorra Ranucci non ha fatto niente guai telefono",
             "La frase chiave della delazione camorristica: 'Ranucci a noi non ha fatto niente e questi sono guai che non vogliamo'."),
            ("15:37", "15:51", "Il patto rifiutato di 'buttare merda' su Sig",
             "Mutone vacanza pagata condizione buttare merda Sigfrido",
             "L'autista svela la contropartita chiesta dai mandanti per finanziare la sua fuga: screditare 'Sig'."),
            ("17:04", "17:19", "Il messaggio dall'Africa di O'Nir",
             "Messaggio Africa O'Nir il nero avvocato Cola",
             "L'intervento dall'Africa del misterioso 'O'Nir' che impone alla banda la scelta dell'avvocato."),
            ("20:25", "20:35", "Il nome di Valter Lavitola",
             "Avvocati Cola difensori storici Valter Lavitola",
             "Il passaggio investigativo che collega i difensori del commando a Valter Lavitola."),
            ("21:36", "21:49", "Otto parole svelano l'organigramma",
             "Arresto Pellegrino sussurro avvisa Gomez quell'altro",
             "Durante l'arresto, un sussurro rubato dai Carabinieri rivela l'intera catena di comando."),
            ("28:41", "28:52", "Il mandante è l'amico del cuore della vittima",
             "Valter Lavitola amico del cuore Sigfrido Ranucci 72 telefonate",
             "Il paradosso dell'inchiesta: Valter Lavitola si definisce l'amico del cuore di Sigfrido Ranucci."),
            ("31:14", "31:27", "La confessione finale: 'L'ho fatto per il suo bene'",
             "Resa dei conti cella confessione finale fatto per il suo bene",
             "L'anticipazione del colpo di scena finale: la giustificazione del mandante per aver ordinato la bomba."),
        ],
    },
    {
        "slug": "diretta",
        "id": "4F_YorXCjYA",
        "title": "Attentato Ranucci: rispondo alle vostre domande in diretta",
        "folder_name": "4F_YorXCjYA - Saviano Ranucci diretta",
        "clips": [
            ("04:41", "05:37", "Il confine tra rapporto con le fonti e manipolazione",
             "Rapporto fonti giornalismo d'inchiesta manipolazione Riina Eichmann Valter Lavitola Sigfrido Ranucci",
             "Saviano analizza il cortocircuito tra Ranucci e Lavitola: un conto e' dialogare con fonti criminali per conoscere i fatti, un altro e' subire una manipolazione che travalica i perimetri professionali."),
            ("05:37", "06:35", "Il presunto movente di Lavitola: blindare Report e Ranucci",
             "Valter Lavitola movente attentato Report Sigfrido Ranucci inattaccabile ruolo produttore carte giudiziarie",
             "Dalle carte emerge il tentativo di Lavitola di rendere Report inattaccabile e Ranucci insostituibile proprio attraverso lo shock mediatico dell'attentato."),
            ("06:35", "07:31", "Ranucci costruisce inconsapevolmente l'alibi a Lavitola",
             "Perquisizione GIP Ranucci alibi Valter Lavitola sopralluogo casa Torvaianica buona fede",
             "Durante le perquisizioni, Ranucci, ignaro del ruolo dell'amico e convinto di un'ingiustizia, collabora con Lavitola aiutandolo a giustificare la sua presenza nei pressi della villetta."),
            ("08:30", "09:26", "Il calcolo giudiziario sbagliato di Lavitola sulla DDA",
             "Valter Lavitola DDA aggravante mafiosa Procura Pomezia reato danneggiamento strage",
             "Lavitola era convinto che l'attentato sarebbe stato derubricato a semplice danneggiamento presso la procura locale, evitando l'intervento dell'Antimafia."),
            ("14:15", "15:14", "L'avvocato Sergio Cola e l'indizio decisivo sul mandante",
             "Avvocato Sergio Cola Mario Fabrocino Tony Colombo Valter Lavitola banda esecutori parcella",
             "Il ricorso al celebre penalista Sergio Cola - difensore storico di Lavitola e fuori portata economica per la banda - permette agli inquirenti di risalire al livello superiore."),
            ("16:36", "17:36", "Come i Carabinieri hanno piazzato le microspie nel basso",
             "Microspie cimici Carabinieri Antonio Passariello telecamere ventose batteria infiltrazioni",
             "Saviano spiega le modalita' tecniche e investigative con cui i Carabinieri hanno riempito di microspie l'abitazione sorvegliata del bombarolo Antonio Passariello."),
            ("23:25", "24:09", "Perché la camorra ha venduto gli attentatori ai PM",
             "Camorra Avellino Cava Totore delazione antimafia maxi blitz dissociazione",
             "I clan locali hanno denunciato il commando ai magistrati per disinnescare il rischio di un maxi-blitz dell'Antimafia causato da un'azione non autorizzata."),
            ("28:54", "29:54", "Perché i bombaroli si vantavano al bar e l'enigma della scorta",
             "Vanterie bar reputazione criminale piazze spaccio scorta Sigfrido Ranucci appostamento",
             "Raccontare l'attentato serviva agli esecutori per accrescere il proprio prestigio criminale, ma resta il mistero di come non abbiano notato la scorta di Ranucci."),
            ("32:40", "33:40", "La resa dei conti nelle celle cimiciate",
             "Celle cimiciate intercettazioni carcere Pellegrino Valter Lavitola collaborazione sigarette",
             "Messi nella stessa cella intercettata, gli esecutori passano dall'applaudire il presunto silenzio di Lavitola al panico di essere stati traditi e abbandonati senza soldi."),
            ("33:50", "34:50", "Il patto carcerario tra Clesio Tavares e Lavitola",
             "Clesio Tavares Gomez Valter Lavitola carcere protezione Barcellona mitomania",
             "Saviano ricostruisce il debito di protezione nato in cella tra il camerunense Clesio e Lavitola, smontando le bizzarre giustificazioni rese dal faccendiere ai giudici."),
            ("37:27", "38:27", "Il doppio gioco di Lavitola: costruire Ranucci per poi venderlo",
             "Valter Lavitola manipolazione politica candidatura Ranucci Gianni Letta Berlusconi Prodi Fini",
             "Secondo il modus operandi storico dei faccendieri, Lavitola puntava a costruire Ranucci politicamente per ricattare il sistema e rivendersi all'occorrenza le informazioni."),
            ("43:39", "44:35", "Perché un manipolatore esperto si è affidato a degli sprovveduti",
             "Valter Lavitola Clesio Tavares Gomez arroganza errore operativo Pomezia depistaggio albanesi",
             "Lavitola non poteva contattare direttamente i sicari e si e' fidato dell'intermediario Clesio, convinto che la pista dei falsi albanesi avrebbe fermato l'indagine a Pomezia."),
            ("45:29", "46:20", "Un attentato low-cost da 15.000 euro e il ricatto morale",
             "Budget attentato 15000 euro arroganza Valter Lavitola ricatto morale Sigfrido Ranucci",
             "Senza disporre di grandi capitali, Lavitola ha finanziato un'operazione al ribasso da meno di 15.000 euro, convinto che Ranucci lo avrebbe difeso per evitare il sospetto di auto-attentato."),
        ],
        "hooks": [
            ("05:09", "05:24", "Andare a cena con Riina vs farsi manipolare",
             "Cena Riina manipolazione fonti giornalismo",
             "La metafora netta sul confine tra intervistare il crimine e diventarne uno strumento manipolato."),
            ("06:43", "06:58", "Ranucci costruisce l'alibi a chi gli ha messo la bomba",
             "Ranucci collabora Lavitola alibi bomba insaputa",
             "Il paradosso umano dell'inchiesta: la vittima aiuta inconsapevolmente il mandante a crearsi un alibi."),
            ("09:11", "09:24", "Il piano di Lavitola: grande rumore, piccolo reato",
             "Reato danneggiamento strage procura locale rumore mediatico",
             "Il calcolo iniziale dietro l'attentato: ottenere il massimo clamore mediatico rischiando solo un'accusa minore."),
            ("23:40", "23:55", "Perché la camorra ha fatto la spia",
             "Camorra vende banda antimafia maxi blitz",
             "Il motivo pragmatico per cui i clan hanno consegnato gli esecutori ai magistrati."),
            ("33:27", "33:40", "Traditi in carcere senza nemmeno le sigarette",
             "Lavitola collabora bombaroli carcere sigarette",
             "Il crollo delle certezze del commando in cella quando scoprono di essere stati scaricati dal mandante."),
            ("45:35", "45:50", "Un attentato low-cost da meno di 15.000 euro",
             "Errore Lavitola 100000 euro attentato 15000 euro",
             "Il retroscena economico dell'operazione: un attentato organizzato al massimo ribasso con poche migliaia di euro."),
            ("46:04", "46:18", "Il ricatto psicologico su Ranucci",
             "Ranucci protezione Lavitola sospetto auto-attentato",
             "L'ultima carta giocata da Lavitola: contare sulla difesa di Ranucci per evitare l'accusa di essersi messo la bomba da solo."),
        ],
    },
    {
        "slug": "ep3",
        "id": "cQvftrnC5fg",
        "title": "Ranucci sapeva? Il giallo dentro la confessione di Lavitola (ep. 3)",
        "folder_name": "cQvftrnC5fg - Saviano Ranucci Ep.3",
        "clips": [
            ("01:35", "02:31", "Ranucci consegna inconsapevolmente l'indirizzo al mandante",
             "6 settembre 2025 WhatsApp Valter Lavitola Sigfrido Ranucci viale Po 91 Torvaianica villetta bianca due auto",
             "Chiedendo un incontro a casa, Lavitola ottiene direttamente da Ranucci su WhatsApp l'indirizzo esatto e la descrizione delle due auto parcheggiate che diventeranno il bersaglio."),
            ("03:36", "04:28", "La 'staffetta della bomba' e i passaggi di consegne",
             "Cronoprogramma staffetta bomba Ranucci Lavitola Clesio Tavares Gomez esecutori rione Gescal Tecnocasa",
             "Il GIP ricostruisce una catena a compartimenti stagni in quattro passaggi: da Ranucci a Lavitola, da Lavitola a Clesio, fino agli esecutori campani."),
            ("07:06", "08:05", "Il progetto 'Ranucci Premier 2027' e il sondaggio da 8.000 euro",
             "Candidatura Sigfrido Ranucci Premier 2027 sondaggio 8000 euro Valter Lavitola Stefano Cappellini Repubblica Paolo Mieli",
             "Lavitola commissiona un sondaggio professionale da 8.000 euro per lanciare Ranucci come leader del centrosinistra e fa trapelare il dossier ai vertici dei giornali."),
            ("10:33", "11:32", "La gelatina da cava come strumento di posizionamento elettorale",
             "GIP Roma attentato ufficio stampa gelatina da cava esposizione mediatica Rai Report consenso elettorale",
             "Secondo il giudice, Lavitola ha usato l'esplosivo per trasformare Ranucci in un simbolo intoccabile in Rai e lanciarne la visibilita' politica."),
            ("12:05", "13:01", "La sospensione del sondaggio per 'sovraesposizione' e l'estraneità di Ranucci",
             "Cronoprogramma sequestrato 29 giugno sospensione sondaggio sovraesposizione candidato GIP Ranucci estraneo manipolazione",
             "Negli atti spunta la riga surreale sullo stop al sondaggio per 'sovraesposizione del candidato', mentre il GIP certifica che Ranucci era del tutto ignaro dell'attentato."),
            ("15:50", "16:46", "Il tentativo di fuga in Camerun e le microspie al ristorante",
             "4 luglio Fiumicino Addis Abeba Camerun Guardia di Finanza perquisizione Valter Lavitola microspia ristorante",
             "Fermato dalla Guardia di Finanza con le valigie pronte per volare in Camerun da Clesio, il giorno dopo Lavitola racconta tutto al ristorante sotto microspia."),
            ("17:29", "18:26", "L'argomento del Guttalax e la stoccata del colonnello",
             "Valter Lavitola Guttalax colonnello Carabinieri movente per fargli del bene intercettazione ristorante",
             "Lavitola sostiene che se avesse voluto uccidere Ranucci gli avrebbe messo il Guttalax nel piatto, ma resta spiazzato quando il colonnello indovina il movente: 'Per fargli del bene'."),
            ("19:04", "20:02", "La telefonata alle 4 di notte in cui Ranucci costruisce l'alibi all'amico",
             "Telefonata 4 notte microspia auto alibi 15 settembre ponte crollato Torvaianica buona fede Ranucci",
             "Intercettato in viva voce alle 4 del mattino, Ranucci si sforza in buona fede di giustificare i passaggi di Lavitola davanti a casa sua."),
            ("23:21", "24:20", "La rabbia in cella e la tariffa da 1.000 euro per l'attentato",
             "Saverio Mutone Pellegrino D'Avino cella intercettazione sigarette compenso 1000 euro autista bomba",
             "Abbandonati in cella senza nemmeno i soldi per le sigarette, gli esecutori rinfacciano all'autista Mutone di aver rischiato trent'anni di galera per soli 1.000 euro."),
            ("25:31", "26:25", "Gli applausi dei bombaroli in cella davanti alla TV",
             "8 luglio Studio Aperto cella intercettazione interrogatorio Lavitola facoltà non rispondere applausi",
             "Guardando al telegiornale che Lavitola si e' avvalso della facolta' di non rispondere, i tre esecutori esplodono in applausi elogiandone l'omerta'."),
            ("31:10", "32:07", "La confessione di Lavitola davanti al giudice",
             "12 agosto 2026 interrogatorio garanzia Valter Lavitola confessione mandante attentato avvocato Sergio Cola",
             "Nell'interrogatorio di garanzia del 12 agosto, Lavitola cambia strategia e confessa davanti al giudice di essere il mandante dell'attentato."),
            ("32:18", "33:14", "La linea difensiva: potenziare la scorta e l'ordine di sparare",
             "Movente difensivo scorta Ranucci 2 a 8 agenti spari villetta bomba GIP domiciliari respinti",
             "Lavitola giustifica l'atto come un modo per far potenziare la scorta all'amico sostenendo di aver chiesto solo degli spari, ma il giudice non gli crede e lo lascia in carcere."),
            ("33:51", "34:44", "Il giallo del 'non comment' e l'estraneità di Ranucci",
             "Stampa Ranucci intuito piano avvocato Cola non comment Lavitola estraneità nessuna complicità",
             "Saviano smonta le ambiguita' mediatiche sul 'no comment' dell'avvocato Cola, ribadendo che lo stesso Lavitola a verbale ha escluso qualsiasi accordo con Ranucci."),
            ("36:45", "37:41", "La trappola dell'amicizia: quando il potere corrompe con un abbraccio",
             "Giornalismo d'inchiesta Report manipolazione affettiva potere corruzione abbraccio Valter Lavitola",
             "Saviano chiude con una riflessione sul nuovo volto del potere: cio' che vent'anni di querele e minacce non avevano scalfito e' stato violato dalla lusinga e dall'affetto."),
        ],
        "hooks": [
            ("02:02", "02:14", "La vittima indica il bersaglio al mandante",
             "WhatsApp Ranucci indirizzo viale Po 91 villetta bianca due auto",
             "Ranucci invia inconsapevolmente a Lavitola l'indirizzo esatto e il dettaglio delle due auto che saranno colpite."),
            ("07:15", "07:30", "Un sondaggio da 8.000 euro per Ranucci Premier",
             "Lavitola sondaggio professionale 8000 euro potenziale elettorale Ranucci",
             "Lavitola paga 8.000 euro piu' IVA per testare il potenziale elettorale di Ranucci come candidato Premier."),
            ("11:08", "11:20", "La gelatina da cava come ufficio stampa",
             "GIP attentato ufficio stampa Lavitola gelatina da cava posizionamento elettorale",
             "Per il GIP di Roma, Lavitola ha usato la dinamite come ufficio stampa per lanciare politicamente Ranucci."),
            ("12:16", "12:30", "Sondaggio sospeso per sovraesposizione del candidato",
             "Cronoprogramma 29 giugno sospensione sondaggio sovraesposizione candidato",
             "La riga piu' surreale degli atti: il sondaggio politico fermato perche' la bomba ha dato troppa visibilita' al candidato."),
            ("17:29", "17:43", "La difesa assurda del Guttalax",
             "Lavitola Ranucci cena veleno Guttalax diarrea",
             "Lavitola intercettato: 'Mangiamo insieme tre volte al mese, se volevo ucciderlo gli mettevo il Guttalax nel piatto'."),
            ("17:57", "18:12", "Il colonnello azzecca il movente e Lavitola crolla",
             "Colonnello movente per fargli del bene Lavitola cazzo mi ha fottuto",
             "Quando il colonnello gli dice 'l'hai fatto per fargli del bene', Lavitola ammette sotto microspia: 'Cazzo, mi ha fottuto'."),
            ("24:05", "24:20", "Un attentato pagato 1.000 euro",
             "Pellegrino Mutone 1000 euro macchina bomba",
             "Lo sfogo in cella svela la cifra ridicola pagata all'autista per piazzare la bomba: appena 1.000 euro."),
            ("31:19", "31:32", "La confessione di Lavitola: 'Sono io il mandante'",
             "Interrogatorio garanzia Lavitola confessa mandante attentato Ranucci",
             "Davanti ai giudici, Valter Lavitola crolla e confessa: 'Sono io il mandante dell'attentato a Ranucci'."),
            ("37:29", "37:41", "Il potere che ti frega con un abbraccio",
             "Potere corruzione bustarelle affetto abbraccio delegittimazione",
             "La sintesi finale di Saviano: il potere non corrompe piu' con le bustarelle, ma ti neutralizza con un abbraccio."),
        ],
    },
    {
        "slug": "tg1",
        "id": "bsxRxVJRnOI",
        "title": "Lavitola al Tg1: \"Io e Ranucci saremmo stati sciocchi a organizzare un finto attentato\"",
        "folder_name": "bsxRxVJRnOI - Lavitola Tg1",
        "clips": [
            ("00:00", "00:46", "La smentita di Lavitola sull'attentato e sulle date del sondaggio",
             "Valter Lavitola Tg1 smentita attentato Sigfrido Ranucci candidato Campo Largo calendario ottobre giugno",
             "Intervistato dal Tg1, Valter Lavitola respinge l'accusa di aver organizzato l'attentato per promuovere politicamente Ranucci, sostenendo l'incompatibilita' temporale tra l'esplosione di ottobre e il sondaggio di giugno."),
            ("00:46", "01:33", "La versione di Lavitola sul sondaggio europeo e le correzioni di Ranucci",
             "Sondaggio leader sinistra Europa democratici socialisti invito pranzo Sigfrido Ranucci correzione domande",
             "Lavitola giustifica il questionario come un sondaggio internazionale sui leader della sinistra europea, affermando di aver insistito a pranzo affinche' Ranucci correggesse quattro domande."),
            ("01:33", "02:13", "Minacce di querela, il rientro dal Camerun e la delusione verso Ranucci",
             "Querela Report factotum autista Camerun rientro Sigfrido Ranucci amicizia gratitudine figlio",
             "Lavitola minaccia querele sulle presunte mediazioni per Report, annuncia che il suo collaboratore rientrera' dal Camerun e si dice amareggiato dai dubbi espressi pubblicamente da Ranucci sulla loro amicizia."),
        ],
        "hooks": [
            ("00:25", "00:40", "La difesa provocatoria di Lavitola al Tg1",
             "Lavitola imbecille deficienti finto attentato Ranucci",
             "La replica diretta di Lavitola alle telecamere: 'Saremmo stati due deficienti ad organizzare insieme un finto attentato'."),
            ("01:22", "01:33", "Lavitola ammette che Ranucci ha corretto il sondaggio",
             "Lavitola sfida Ranucci correzione quattro domande sondaggio",
             "Lavitola racconta come ha convinto Ranucci a rivedere le domande del sondaggio politico."),
            ("01:55", "02:05", "Lo strappo sull'amicizia con Ranucci",
             "Ranucci dubbio amicizia Lavitola dichiarazioni",
             "Lavitola critica il 'se' usato da Ranucci nelle sue dichiarazioni, mettendo in discussione il loro rapporto d'amicizia."),
        ],
    },
]


def split_vector(vector: str) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for part in vector.split(","):
        token = part.strip()
        if not token or token.lower() in seen:
            continue
        seen.add(token.lower())
        out.append(token)
    return out


def segment(src: dict, row: tuple[str, str, str, str, str], category: str) -> dict:
    start, end, name, vector, summary = row
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": src["title"],
        "source_channel": "Roberto Saviano",
        "summary": summary,
        "topics": split_vector(vector),
    }


def build_segments(src: dict) -> list[dict]:
    segments = [segment(src, row, "hook") for row in src["hooks"]]
    segments.extend(segment(src, row, "podcast") for row in src["clips"])
    return segments


def build_payload(src: dict, folder_id: str) -> dict:
    return {
        "url": f"https://www.youtube.com/watch?v={src['id']}",
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "require_transcript_ready": True,
        "destination": {"folder_id": folder_id, "create_subfolder": False},
        "segments": build_segments(src),
    }


def http(method: str, path: str, body: dict | None = None,
         headers: dict | None = None, timeout: int = 180) -> dict:
    data = None
    hdrs = {"X-Velox-Admin-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    hdrs.update(headers or {})
    req = urllib.request.Request(BASE + path, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode(errors="ignore")
        raise SystemExit(f"HTTP {exc.code} {method} {path}: {detail}") from None
    return json.loads(raw) if raw.strip() else {}


def load(path: Path) -> dict | None:
    try:
        return json.loads(path.read_text())
    except (OSError, json.JSONDecodeError):
        return None


def save(path: Path, body: object) -> None:
    path.write_text(json.dumps(body, indent=2, ensure_ascii=False) + "\n")


def poll(src: dict, job_id: str, timeout: int, interval: int) -> dict:
    deadline = time.time() + timeout
    last = None
    log_path = JOB_DIR / "poll.log"
    while time.time() < deadline:
        body = http("GET", f"/api/jobs/{job_id}/full")
        status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        line = (
            f"{time.strftime('%H:%M:%S')} {src['slug']} {status} "
            f"{body.get('progress')} {body.get('current_detail', '')}"
        )
        if line != last:
            with log_path.open("a") as fh:
                fh.write(line + "\n")
            last = line
        save(JOB_DIR / f"job.{src['slug']}.latest.json", body)
        if status in {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}:
            return body
        time.sleep(interval)
    return {"status": "TIMEOUT", "job_id": job_id}


def write_results(src: dict, body: dict) -> dict:
    items = (body.get("result") or {}).get("items") or []
    rows = [
        {
            "asset_id": item.get("id"),
            "name": item.get("name"),
            "start": item.get("start"),
            "end": item.get("end"),
            "duration_seconds": item.get("duration_seconds"),
            "status": item.get("status"),
            "local_path": item.get("local_path"),
            "size_bytes": item.get("size_bytes"),
            "content_sha256": item.get("content_sha256"),
            "drive_file_id": item.get("drive_file_id"),
            "drive_link": item.get("drive_link"),
            "drive_folder_id": item.get("drive_folder_id"),
        }
        for item in items
    ]
    result = {
        "video_id": src["id"],
        "video_url": f"https://www.youtube.com/watch?v={src['id']}",
        "title": src["title"],
        "job_id": body.get("id") or (body.get("job") or {}).get("id"),
        "job_status": body.get("status") or (body.get("job") or {}).get("status"),
        "destination_folder_id": src["folder_id"],
        "destination_folder_name": src["folder_name"],
        "requested": len(build_segments(src)),
        "processed": sum(1 for r in rows if r["status"] == "processed"),
        "failed": sum(1 for r in rows if r["status"] not in ("processed", "skipped")),
        "with_drive_file": sum(1 for r in rows if r["drive_file_id"]),
        "assets": rows,
    }
    save(JOB_DIR / f"results.{src['slug']}.json", result)
    return result


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source", choices=[s["slug"] for s in SOURCES] + ["all"], default="all")
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--no-wait", action="store_true")
    parser.add_argument("--timeout", type=int, default=10800)
    parser.add_argument("--interval", type=int, default=20)
    args = parser.parse_args()

    sources = [s for s in SOURCES if args.source in ("all", s["slug"])]
    payloads = {}
    for src in sources:
        folders = load(JOB_DIR / "folders.json") or {}
        entry = folders.get(src["slug"]) or {}
        folder_id = entry.get("folder_id") if isinstance(entry, dict) else entry
        if not folder_id:
            raise SystemExit(f"missing Drive folder id for {src['slug']} — run drive-create-folder first")
        src["folder_id"] = folder_id
        payload = build_payload(src, folder_id)
        payloads[src["slug"]] = payload
        save(JOB_DIR / f"payload.{src['slug']}.json", payload)
        print(
            f"built {src['id']}: {len(payload['segments'])} segments "
            f"({len(src['hooks'])} hook + {len(src['clips'])} clip) -> "
            f"{src['folder_name']}"
        )

    if args.build_only:
        return 0

    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth", file=sys.stderr)
        return 2

    for src in sources:
        slug = src["slug"]
        submission_path = JOB_DIR / f"submission.{slug}.json"
        submission = load(submission_path) or {}
        job_id = submission.get("job_id")
        if job_id:
            existing = load(JOB_DIR / f"job.{slug}.latest.json") or {}
            if (existing.get("status") or "") in {"SUCCEEDED", "INDEX_PENDING"}:
                print(f"skip {slug}: already {existing.get('status')} ({job_id})")
                continue
        if not job_id:
            ack = http(
                "POST",
                "/api/clips/process",
                payloads[slug],
                {"Idempotency-Key": f"ranucci-saviano-20261203-{src['id']}-v2"},
            )
            job_id = ack.get("job_id")
            if isinstance(job_id, dict):
                job_id = job_id.get("id")
            if not job_id:
                raise SystemExit(f"no job_id in ACK for {slug}: {ack}")
            save(
                submission_path,
                {
                    "video_id": src["id"],
                    "job_id": job_id,
                    "requested": len(payloads[slug]["segments"]),
                    "destination_folder_id": src["folder_id"],
                    "ack": ack,
                },
            )
            print(f"submitted {slug}: {job_id} ({len(payloads[slug]['segments'])} clips)")

        if args.no_wait:
            continue

        body = poll(src, job_id, args.timeout, args.interval)
        status = body.get("status") or (body.get("job") or {}).get("status")
        print(f"{slug}: {status} ({job_id})")
        result = write_results(src, body)
        print(json.dumps({k: result[k] for k in (
            "requested", "processed", "failed", "with_drive_file")}, indent=2))

    manifest = {
        "date": "2026-12-03",
        "project": "Ranucci",
        "kind": "youtube_clip.extract",
        "destination_folder_id": RANUCCI_FOLDER_ID,
        "destination_folder_name": "Ranucci",
        "sources": [],
    }
    for src in sources:
        res = load(JOB_DIR / f"results.{src['slug']}.json") or {}
        manifest["sources"].append(
            {
                "slug": src["slug"],
                "video_id": src["id"],
                "title": src["title"],
                "url": f"https://www.youtube.com/watch?v={src['id']}",
                "destination_folder_id": src.get("folder_id"),
                "destination_folder_name": src["folder_name"],
                "hook_segments": len(src["hooks"]),
                "clip_segments": len(src["clips"]),
                "requested": res.get("requested"),
                "processed": res.get("processed"),
                "failed": res.get("failed"),
                "with_drive_file": res.get("with_drive_file"),
                "job_id": res.get("job_id"),
                "job_status": res.get("job_status"),
            }
        )
    for key in ("requested", "processed", "failed", "with_drive_file"):
        manifest[key] = sum((s.get(key) or 0) for s in manifest["sources"])
    save(JOB_DIR / "manifest.json", manifest)
    print(json.dumps(manifest, indent=2))
    return 0 if manifest["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
