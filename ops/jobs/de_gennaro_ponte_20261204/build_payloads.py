#!/usr/bin/env python3
"""Tre nuove fonti De Gennaro — clip + hook (2026-12-04).

Fonti (nessuna ha asset nel catalogo prima di questo job):

* xZBdMoRjtKs — Saviano, "Che ruolo ha avuto De Gennaro nel Ponte sullo
  Stretto secondo le carte? (parte 3)";
* -poVLlkTLZk — Carofiglio sul caso De Gennaro;
* YoeiECE9uxA — "Gianni De Gennaro: le verità incompiute della Repubblica".

Ogni fonte produce due famiglie di segmenti:
  * `hook_15s`  — 7/5/7 hook da massimo 15 s, per l'apertura dei video;
  * `inchiesta` — 14/8/12 clip da massimo 60 s, per il corpo.

Payload: POST /api/clips/process. Destination: folder Drive De Gennaro
`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` (stessa dei job stock e THU).

Gli asset id sono deterministici (`yt_<videoID>_<start>_<end>_v1`), quindi un
rerun con la stessa idempotency key non duplica né i job né le clip.

Uso (il token lo inietta scripts/with-velox-auth):
  scripts/with-velox-auth python3 ops/jobs/de_gennaro_ponte_20261204/build_payloads.py --build-only
  scripts/with-velox-auth python3 ops/jobs/de_gennaro_ponte_20261204/build_payloads.py
  ... --no-wait          # solo submit, esce dopo l'ACK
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
FOLDER_ID = "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI"
MAX_CLIP_SECONDS = 60
MAX_HOOK_SECONDS = 15

# (start, end, topic, vector_description, summary)
SPECS = [
    {
        "id": "xZBdMoRjtKs",
        "slug": "saviano-ponte-parte3",
        "title": "Che ruolo ha avuto De Gennaro nel Ponte sullo Stretto secondo le carte? (parte 3)",
        "channel": "",
        "hooks": [
            ("00:00", "00:14", "Il compromesso morale dello Stato",
             "Procura Caltanissetta compromesso Stato bene male lotta mafia",
             "L'interrogativo centrale delle carte di Caltanissetta: quanto può il bene negoziare o allearsi col male per trionfare?"),
            ("00:23", "00:38", "L'accusa sui documenti bruciati e il silenzio di Contorno",
             "Gianni De Gennaro Salvatore Contorno collaboratore giustizia occultamento distruzione atti 1989",
             "Secondo i PM, dal 2023 De Gennaro avrebbe distrutto documenti e imposto il silenzio al pentito Totuccio Contorno sui fatti del 1989."),
            ("06:47", "07:02", "La svolta del G8 di Genova e la Scuola Diaz",
             "G8 Genova luglio 2001 Scuola Diaz Gianni De Gennaro Capo Polizia difesa tecnica",
             "Nel luglio 2001, con l'irruzione alla Scuola Diaz durante il G8 di Genova, si consuma il punto di non ritorno nella carriera di De Gennaro."),
            ("11:30", "11:45", "La fuga di notizie sulle indagini antimafia al Ponte",
             "Michele Prestipino Gianni De Gennaro Francesco Gratteri fughe notizie indagini mafia Ponte Stretto Messina",
             "Il 1° aprile 2025 il magistrato Michele Prestipino rivela a De Gennaro e Gratteri le indagini riservate sulle infiltrazioni mafiose attorno al Ponte."),
            ("15:41", "15:54", "La confessione intercettata sulle carte bruciate",
             "intercettazioni Gianni De Gennaro novembre 2025 distruzione rogo atti Totuccio Contorno",
             "Intercettato nel novembre 2025, lo stesso De Gennaro ammette di aver riletto e bruciato i vecchi atti riguardanti Totuccio Contorno per evitare un autogol."),
            ("26:15", "26:30", "Deep State e guerre tra bande istituzionali",
             "Deep State Italia guerre bande istituzioni dossieraggi intimidazioni Procura Caltanissetta",
             "Le carte di Caltanissetta svelano l'esistenza di un Deep State italiano fatto di dossier, ricatti e guerre interne tra apparati dello Stato."),
            ("30:17", "30:32", "La metafora della 'vestizione da sposa'",
             "Gianni De Gennaro intercettazioni metafora vestizione sposa accusa giudiziaria",
             "Intercettato mentre parla dell'inchiesta a suo carico, De Gennaro paragona la costruzione delle accuse contro di lui alla 'vestizione da sposa'."),
        ],
        "clips": [
            ("00:23", "01:14", "La tesi della Procura di Caltanissetta e i limiti probatori",
             "Gianni De Gennaro Procura Caltanissetta Salvatore Contorno strage Via D'Amelio 1989 1992 depistaggio",
             "I PM ipotizzano che De Gennaro abbia distrutto carte e silenziato Contorno per coprire i fatti del 1989 e i depistaggi di Via D'Amelio, ma il nesso tra l'89 e il '92 non è mai stato provato da un giudice."),
            ("01:44", "02:44", "L'ascesa nei vertici dello Stato e delle partecipate",
             "Gianni De Gennaro carriera Antimafia DIA Capo Polizia DIS servizi segreti Mario Monti Finmeccanica Leonardo Eurolink",
             "Ricostruzione della parabola di potere di De Gennaro: dal Nucleo Anticrimine e la DIA alla guida di Polizia, servizi segreti (DIS), Finmeccanica-Leonardo fino alla presidenza di Eurolink."),
            ("03:04", "04:03", "Il metodo Falcone-Caponnetto e il confine con la politica",
             "Giovanni Falcone Antonino Caponnetto Paolo Borsellino pool antimafia Cosa Nostra connivenza politica",
             "De Gennaro conosceva il metodo del pool di Caponnetto: colpire prima la struttura militare ed economica di Cosa Nostra, lasciando sullo sfondo i difficili intrecci politici."),
            ("06:47", "07:44", "Il G8 di Genova 2001 e la frattura sull'autorevolezza",
             "G8 Genova luglio 2001 Scuola Diaz Gianni De Gennaro Francesco Colucci processo assoluzione",
             "Pur uscendo assolto dai processi sui fatti della Scuola Diaz e sulle presunte pressioni all'ex questore Colucci, De Gennaro subisce una grave perdita di credibilità morale per non essersi assunto responsabilità."),
            ("08:28", "09:20", "La presidenza di Eurolink e il Ponte sullo Stretto",
             "Ponte sullo Stretto Messina Eurolink Webuild Sacyr appalti 15 miliardi Direzione Nazionale Antimafia",
             "Dal luglio 2023 De Gennaro guida Eurolink, consorzio da 15 miliardi di euro per il Ponte sullo Stretto, un'opera già monitorata dalla Direzione Nazionale Antimafia per il rischio di infiltrazioni."),
            ("09:20", "10:20", "La rete di ex magistrati e poliziotti attorno al Ponte",
             "Gianni De Gennaro Luciano Violante Giovanni Salvi Giuseppe Pignatone Francesco Gratteri Guido Longo organismo vigilanza",
             "De Gennaro costruisce una rete di fiducia attorno all'opera piazzando ex vertici delle istituzioni come Giovanni Salvi all'organismo di vigilanza, Francesco Gratteri alla sicurezza e contattando Guido Longo."),
            ("11:30", "12:30", "Il pranzo con Michele Prestipino e le fughe di notizie",
             "Michele Prestipino Gianni De Gennaro Francesco Gratteri indagini antimafia Gioia Tauro Vibonese processo trattativa",
             "Durante un pranzo nell'aprile 2025, il magistrato Prestipino svela a De Gennaro e Gratteri le indagini sulle cosche calabresi interessate al Ponte; i due commentano che finirà come il processo Trattativa."),
            ("13:30", "14:25", "Il problema delle 'porte girevoli' tra Stato e imprese",
             "porte girevoli conflitto interessi Capo Polizia procuratore antimafia consorzi aziende Stato democrazia",
             "Riflessione sul passaggio diretto di ex capi della polizia e magistrati ai vertici di grandi consorzi o aziende di Stato, un meccanismo che getta ombre sull'indipendenza del mandato precedente."),
            ("15:41", "16:38", "Atti bruciati, computer offline e comunicazioni segrete",
             "Gianni De Gennaro Totuccio Contorno Pacetto distruzione atti computer offline GIP precauzioni",
             "Le intercettazioni svelano i metodi clandestini usati da De Gennaro: documenti di Contorno bruciati, copie salvate su un PC mai connesso a internet, telefoni lasciati fuori dai terrazzi e pizzini."),
            ("18:50", "19:50", "Le critiche all'inchiesta e l'assenza di prove su Via D'Amelio",
             "Attilio Bolzoni Fabio Repici GIP strage Via D'Amelio Capaci Arnaldo La Barbera agenda rossa",
             "Giornalisti come Bolzoni, l'avvocato Repici e lo stesso GIP evidenziano un vuoto probatorio: l'inchiesta non dimostra alcun nesso concreto tra De Gennaro, la gestione Contorno dell'89 e il depistaggio di Via D'Amelio."),
            ("24:27", "25:23", "La storica rivalità tra Polizia e Carabinieri del ROS",
             "ROS Carabinieri Mario Mori Polizia Gianni De Gennaro Guido Longo cattura Totò Riina Pacetto",
             "L'indagine riapre la faida mai sopita tra la Polizia di De Gennaro e i Carabinieri del ROS di Mario Mori sulla cattura di Riina, con l'ambigua figura di Pacetto che mantiene rapporti con entrambi."),
            ("26:15", "27:01", "Deep State, ricatti e il potere dell'economia mafiosa",
             "Deep State Italia economia mafiosa ricatti dossier istituzioni potere politico",
             "Secondo Saviano, le carte confermano l'esistenza di guerre tra bande istituzionali e un sistema Paese condizionato dai ricatti e dal peso dell'economia mafiosa."),
            ("27:25", "28:25", "Il rapporto di De Gennaro con la stampa e la fine dello schermo mediatico",
             "Gianni De Gennaro giornalisti cronaca giudiziaria fuga notizie intercettazioni microspia 2026",
             "De Gennaro aveva gestito per decenni i rapporti con i giornalisti orientando le narrazioni, ma con la diffusione incontrollata delle intercettazioni nel 2026 quello schermo protettivo crolla."),
            ("30:17", "31:14", "La 'vestizione da sposa' e il timore di riscrivere la storia",
             "Gianni De Gennaro intercettazioni vestizione sposa via Caetani Natoli Cirillo storia d'Italia",
             "Nelle ultime intercettazioni, De Gennaro denuncia una costruzione accusatoria cucita a strati ('vestizione da sposa') e accusa i PM di voler riscrivere la storia d'Italia senza conoscerne i meccanismi."),
        ],
    },
    {
        "id": "-poVLlkTLZk",
        "slug": "carofiglio-caso-de-gennaro",
        "title": 'Carofiglio sul caso De Gennaro: "Emergono zone di opacità. Non sappiamo cosa nascondessero"',
        "channel": "",
        "hooks": [
            ("00:41", "00:55", "Perplessità sulla richiesta di misura cautelare",
             "Gianrico Carofiglio misura cautelare Gianni De Gennaro richiesta pubblico ministero perplessità",
             "Carofiglio esprime perplessità sulla richiesta di misura cautelare dei PM, scritta al condizionale invece che all'indicativo."),
            # 02:05 nella specifica = 16 s; accorciato a 02:04 per il tetto hook di 15 s.
            ("01:49", "02:04", "Le zone di opacità evidenziate dal GIP",
             "GIP indagine depistaggio zone opacità segreti Gianni De Gennaro",
             "Il GIP esclude indizi sufficienti sul depistaggio, ma conferma l'esistenza di zone di opacità su ciò che veniva nascosto."),
            ("02:23", "02:38", "L'esclusione del coinvolgimento nel depistaggio di Via D'Amelio",
             "Gianni De Gennaro depistaggio strage Via D'Amelio sentenze passate in giudicato Arnaldo La Barbera",
             "Secondo Carofiglio, De Gennaro non era coinvolto nel depistaggio di Via D'Amelio, già attribuito con sentenza definitiva al gruppo di La Barbera."),
            ("03:05", "03:20", "Il vero timore legato al pentito Contorno",
             "Salvatore Contorno pentito mafia preoccupazione fatti precedenti stragi",
             "La reale preoccupazione sulle possibili rivelazioni dell'ex pentito Contorno riguardava probabilmente fatti precedenti alle stragi del 1992."),
            ("07:16", "07:31", "La manipolazione degli investigatori da parte dei pentiti",
             "collaboratori giustizia pentiti manipolazione investigatori gestione dichiarazioni",
             "Carofiglio ricorda come in passato alcuni investigatori, mossi dall'entusiasmo, si siano fatti manipolare dai collaboratori di giustizia."),
        ],
        "clips": [
            ("00:23", "01:21", "Analisi tecnica della richiesta dei PM e del provvedimento del GIP",
             "Gianrico Carofiglio Marco Travaglio richiesta misura cautelare PM GIP modo condizionale indagine",
             "Carofiglio giudica l'indagine condotta con professionalità, ma critica la richiesta cautelare dei PM per l'uso eccessivo del condizionale in una fase avanzata, elogiando invece la solidità tecnica dell'ordinanza del GIP."),
            ("01:49", "02:49", "Zone di opacità e depistaggio di Via D'Amelio",
             "GIP depistaggio Via D'Amelio Gianni De Gennaro Arnaldo La Barbera sentenze passate in giudicato",
             "Pur riconoscendo le zone di opacità evidenziate dal giudice, Carofiglio ritiene improbabile un coinvolgimento di De Gennaro nel depistaggio di Via D'Amelio, già imputato definitivamente al gruppo di Arnaldo La Barbera."),
            ("02:49", "03:44", "I rapporti con La Barbera, il caso Contorno e il 'deep state'",
             "Arnaldo La Barbera Gianni De Gennaro Salvatore Contorno pentito deep state",
             "I legami con La Barbera e il timore per le dichiarazioni di Totuccio Contorno rimandano a vicende precedenti alle stragi; Carofiglio evita però di interpretare le ultime parole di De Gennaro prima del suicidio."),
            # 05:35 nella specifica = 63 s; accorciato a 05:32 per il tetto clip di 60 s.
            ("04:32", "05:32", "Le luci dell'antimafia e le ombre del G8 di Genova",
             "Gianni De Gennaro Cosa Nostra Corleonesi G8 Genova Scuola Diaz Cassazione",
             "Bilancio della figura di De Gennaro: fondamentale nella sconfitta dei Corleonesi, ma segnato dalle zone grigie del G8 di Genova, vicenda da cui uscì assolto in Cassazione solo in punta di diritto."),
            ("06:16", "07:16", "La stagione delle stragi e la gestione dei collaboratori di giustizia",
             "collaboratori giustizia magistrati poliziotti Cosa Nostra missione antimafia",
             "Carofiglio rievoca il clima degli anni delle stragi mafiose, spiegando come l'urgenza di contrastare l'attacco allo Stato abbia talvolta ridotto il rigore nella gestione dei collaboratori di giustizia."),
            ("07:16", "08:15", "Il rischio di manipolazione tra investigatori e pentiti",
             "collaboratori giustizia pentiti benefici legge manipolazione investigatori",
             "Sulla base della propria esperienza con decine di pentiti, l'ex magistrato spiega come alcuni collaboratori abbiano cercato di sfruttare la propria posizione arrivando a condizionare gli stessi investigatori."),
            ("08:30", "09:30", "Il dibattito sul riarmo dell'Ucraina e il futuro del Campo Largo",
             "Ucraina riarmo diplomazia Movimento 5 Stelle AVS Partito Democratico Campo Largo",
             "Spostandosi sull'attualità politica, Carofiglio analizza le divisioni tra M5S, AVS e PD sull'invio di armi all'Ucraina, sostenendo che tali divergenze non comprometteranno l'alleanza progressista."),
            ("10:12", "11:12", "Ucraina, Zelensky e la necessità di uno scenario diplomatico concreto",
             "Ucraina Volodymyr Zelensky invasione russa soluzione diplomatica guerra",
             "Pur riconoscendo le opacità nella gestione dei fondi e del conflitto, Carofiglio distingue tra Zelensky e il popolo ucraino invaso, chiedendo proposte diplomatiche concrete oltre gli slogan."),
        ],
    },
    {
        "id": "YoeiECE9uxA",
        "slug": "verita-incompiute-repubblica",
        "title": "Gianni De Gennaro: le verità incompiute della Repubblica",
        "channel": "",
        "hooks": [
            ("00:42", "00:57", "La microspia nel Centro Studi Americani",
             "Gianni De Gennaro intercettazioni marzo 2026 Centro Studi Americani diplomatici",
             "Nel marzo 2026 De Gennaro scopre di essere intercettato dentro il Centro Studi Americano, uno dei luoghi più protetti al mondo."),
            ("01:04", "01:18", "Il crollo delle protezioni USA e la corsa a distruggere atti",
             "Gianni De Gennaro Stati Uniti protezioni distruzione documenti Totuccio Contorno",
             "Capito che le sue protezioni negli Stati Uniti sono crollate, De Gennaro inizia a distruggere documenti e a cercare di silenziare Totuccio Contorno."),
            ("04:49", "05:03", "L'inchiesta civetta di Caltanissetta",
             "Carlo Taormina Procura Caltanissetta inchiesta civetta depistaggio Gianni De Gennaro",
             "Secondo l'avvocato Carlo Taormina, l'indagine di Caltanissetta sul depistaggio è solo un'inchiesta civetta rispetto a segreti ben più gravi."),
            ("08:27", "08:42", "L'autopunizione di De Gennaro",
             "Gianni De Gennaro suicidio autopunizione sistema sicurezza Stato",
             "Taormina legge il suicidio di De Gennaro come un'autopunizione davanti a un'inchiesta giudiziaria ormai divenuta irrefrenabile."),
            ("09:15", "09:30", "Il guanto di sfida lanciato ai vertici dello Stato",
             "Gianni De Gennaro guanto sfida magistrati politici ordini Stato",
             "Con la sua morte, De Gennaro avrebbe lanciato un guanto di sfida a politici e magistrati che gli diedero ordini, sfidandoli ad andare fino in fondo."),
            ("21:34", "21:49", "Polizia e Carabinieri al posto della politica",
             "1992 1994 Carabinieri Polizia trattativa Cosa Nostra vuoto politico",
             "Tra il 1992 e il 1994, in pieno vuoto istituzionale, Carabinieri e Polizia si sostituirono alla politica trattando per fermare le stragi."),
            ("32:46", "33:01", "Lo Stato parallelo nell'ombra",
             "poteri occulti Stato parallelo catene influenza dossier protezioni",
             "Accanto allo Stato visibile opererebbe un piano parallelo fatto di dossier, protezioni incrociate e mediazioni sottratte al controllo pubblico."),
        ],
        "clips": [
            ("00:19", "01:18", "L'auto rubata e la microspia al Centro Studi Americano",
             "Giuseppe Bascietto Gianni De Gennaro furto auto hard disk Parco Acquedotti Roma Centro Studi Americano 2026 Totuccio Contorno",
             "Giuseppe Bascietto individua due svolte recenti: il furto dell'auto della collaboratrice di De Gennaro con hard disk e documenti nel 2024, e la scoperta nel 2026 di una microspia al Centro Studi Americano, segnale del crollo delle sue protezioni USA."),
            ("02:09", "03:07", "Il rientro di Totuccio Contorno in Sicilia nel 1988",
             "Totuccio Contorno Gianni De Gennaro Arnaldo La Barbera Criminalpol FBI Corte Cassazione 1988",
             "Ricostruzione del rientro in Sicilia di Totuccio Contorno nel 1988: nonostante il divieto di soggiorno a Palermo e i contatti tra De Gennaro e l'FBI, l'ex pentito viene lasciato ai confini della provincia palermitana dando inizio a una faida."),
            ("04:49", "05:49", "Taormina: l'indagine di Caltanissetta è un'inchiesta civetta",
             "Carlo Taormina Procura Caltanissetta inchiesta civetta Gianni De Gennaro depistaggio Totuccio Contorno",
             "L'avvocato Carlo Taormina sostiene che le contestazioni sul silenzio imposto a Contorno siano minimali e rappresentino solo un'inchiesta civetta rispetto ai reali e ben più inquietanti dossier gestiti da De Gennaro."),
            ("06:47", "07:44", "I tre filoni nascosti: Mafia-Appalti, Trattativa e Contorno",
             "Gianni De Gennaro mafia appalti trattativa Stato mafia Carabinieri Polizia caso Contorno",
             "Secondo Taormina, De Gennaro non temeva l'arresto tecnico ma la riapertura dei tre grandi filoni che aveva gestito in prima persona: Mafia-Appalti, il ruolo della Polizia nella Trattativa Stato-mafia e l'operazione Contorno."),
            ("08:27", "09:27", "Il suicidio come autopunizione e guanto di sfida",
             "Gianni De Gennaro suicidio autopunizione guanto sfida magistrati Giovanni Falcone sistema sicurezza",
             "Taormina interpreta il suicidio di De Gennaro come un'autopunizione davanti a un'inchiesta ormai inarrestabile e come un guanto di sfida lanciato a politici e magistrati che all'epoca gli impartirono gli ordini."),
            ("11:26", "12:26", "Il debito del G8 di Genova e il vuoto su Via D'Amelio",
             "Stefano Baudino Procura Caltanissetta Arnaldo La Barbera G8 Genova DIS Eurolink strage Via D'Amelio",
             "Stefano Baudino evidenzia che le carte rivelano favori per il Ponte sullo Stretto e l'assunzione al DIS della figlia di La Barbera per un presunto debito legato al G8, ma confermano l'assenza di prove che leghino De Gennaro al depistaggio di Via D'Amelio."),
            ("13:09", "14:09", "Il corto circuito tra Commissione Antimafia e Caltanissetta",
             "Commissione Antimafia Chiara Colosimo Mario Mori dossier mafia appalti Procura Caltanissetta",
             "Baudino sottolinea l'imbarazzo politico nella maggioranza: la Commissione Antimafia guidata da Chiara Colosimo aveva puntato tutto sulla pista Mafia-Appalti sostenuta dalla Procura di Caltanissetta, ora destabilizzata dal caso De Gennaro."),
            ("18:48", "19:47", "La strategia stragista di Cosa Nostra oltre Mafia-Appalti",
             "strage Capaci strage Via D'Amelio Giuseppe Graviano stragi 1993 ricatto Stato agenda rossa",
             "Contro la tesi del dossier Mafia-Appalti come unico movente, viene ricordato che tra il 1992 e il 1994 Cosa Nostra, guidata da Giuseppe Graviano, adottò una strategia terroristico-eversiva di ricatto allo Stato aperta a entità esterne."),
            ("21:09", "22:08", "1992-1994: quando Polizia e Carabinieri sostituirono la politica",
             "Tangentopoli Giuliano Amato Oscar Luigi Scalfaro Polizia Carabinieri Mario Mori Vito Ciancimino",
             "Nel vuoto democratico creato da Tangentopoli e dalla crisi del 1992, Polizia e Carabinieri si sostituirono alle istituzioni politiche avviando trattative parallele con figure come Vito Ciancimino per fermare le stragi."),
            ("23:33", "24:33", "Paolo Borsellino, la pista nera e le intercettazioni del 2025",
             "Luca Grossi Paolo Borsellino pista nera Alberto Lo Cicero Stefano Delle Chiaie Centro Studi Americani",
             "Luca Grossi richiama gli appunti di Borsellino del giugno 1992 sui contatti con Alberto Lo Cicero e le intercettazioni del 2025 al Centro Studi Americano, in cui De Gennaro lamentava il tentativo di estromettere l'estremismo nero dalle indagini."),
            ("28:42", "29:42", "La convergenza di interessi e la pista tedesca di Alfred Schaudinn",
             "strage Via D'Amelio Alfred Schaudinn Rapido 904 strage Capaci telecomando convergenza interessi",
             "L'eliminazione di Paolo Borsellino viene letta come una convergenza di interessi criminali diversi, citando anche la presenza dell'artificiere tedesco Alfred Schaudinn, legato sia al Rapido 904 sia all'esplosivo di Capaci."),
            ("33:27", "34:27", "Lo Stato sotto ricatto: mafia, P2 e finanza negli anni '90",
             "Carlo Taormina loggia P2 ricatto Stato organizzazioni mafiose finanza anni 90",
             "Taormina descrive il periodo 1990-1992 come un'aggressione concentrica allo Stato da parte di criminalità organizzata, alta finanza e centri di potere occulti come la P2."),
        ],
    },
]


def to_seconds(stamp: str) -> int:
    parts = [int(p) for p in stamp.split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    if len(parts) == 3:
        return parts[0] * 3600 + parts[1] * 60 + parts[2]
    raise ValueError(f"bad timestamp {stamp!r}")


def hms(seconds: int) -> str:
    h, rem = divmod(int(seconds), 3600)
    m, s = divmod(rem, 60)
    return f"{h:02d}:{m:02d}:{s:02d}"


def segments_for(src: dict) -> list[dict]:
    segments: list[dict] = []
    for keep, max_seconds, category in (
        (src["hooks"], MAX_HOOK_SECONDS, "hook_15s"),
        (src["clips"], MAX_CLIP_SECONDS, "inchiesta"),
    ):
        for start, end, topic, vector, summary in keep:
            secs = to_seconds(end) - to_seconds(start)
            if secs <= 0:
                raise SystemExit(f"{src['id']}: non-positive segment {start}-{end}")
            if secs > max_seconds:
                raise SystemExit(f"{src['id']}: {topic} is {secs}s > {max_seconds}s")
            name = f"Hook: {topic}" if category == "hook_15s" else topic
            seg = {
                "start": hms(to_seconds(start)),
                "end": hms(to_seconds(end)),
                "name": name,
                "category": category,
                "summary": summary,
                "topics": [topic, vector],
                "source_title": src["title"],
            }
            if src.get("channel"):
                seg["source_channel"] = src["channel"]
            if category == "hook_15s":
                seg["hook"] = summary
            segments.append(seg)
    seen: set[tuple[str, str]] = set()
    for seg in segments:
        key = (seg["start"], seg["end"])
        if key in seen:
            raise SystemExit(f"{src['id']}: duplicate window {key}")
        seen.add(key)
    return segments


def build_payload(src: dict) -> dict:
    return {
        "url": f"https://www.youtube.com/watch?v={src['id']}",
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "destination": {"folder_id": FOLDER_ID, "create_subfolder": False},
        "segments": segments_for(src),
    }


def http(method: str, path: str, body: dict | None = None,
         headers: dict | None = None, timeout: int = 120) -> dict:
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


def poll(job_id: str, vid: str, timeout: int, interval: int) -> dict:
    deadline = time.time() + timeout
    last = None
    with (JOB_DIR / "poll.log").open("a") as fh:
        while time.time() < deadline:
            body = http("GET", f"/api/jobs/{job_id}/full")
            status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
            line = f"{time.strftime('%H:%M:%S')} {vid} {status} {body.get('progress')} {body.get('current_detail', '')}"
            if line != last:
                fh.write(line + "\n")
                fh.flush()
                last = line
            save(JOB_DIR / f"job.{vid}.latest.json", body)
            if status in {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}:
                return body
            time.sleep(interval)
    return {"status": "TIMEOUT", "job_id": job_id}


def write_results(src: dict, body: dict) -> None:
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
    save(
        JOB_DIR / f"results.{src['id']}.json",
        {
            "video_id": src["id"],
            "video_url": f"https://www.youtube.com/watch?v={src['id']}",
            "title": src["title"],
            "job_id": body.get("id") or (body.get("job") or {}).get("id"),
            "job_status": body.get("status") or (body.get("job") or {}).get("status"),
            "destination_folder_id": FOLDER_ID,
            "requested": len(segments_for(src)),
            "processed": sum(1 for r in rows if r["status"] == "processed"),
            "failed": sum(1 for r in rows if r["status"] not in ("processed", "skipped")),
            "with_drive_file": sum(1 for r in rows if r["drive_file_id"]),
            "assets": rows,
        },
    )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--no-wait", action="store_true")
    parser.add_argument("--timeout", type=int, default=5400)
    parser.add_argument("--interval", type=int, default=15)
    args = parser.parse_args()

    if not TOKEN and not args.build_only:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth", file=sys.stderr)
        return 2

    payloads = {}
    for src in SPECS:
        payload = build_payload(src)
        payloads[src["id"]] = payload
        save(JOB_DIR / f"payload.{src['id']}.json", payload)
        hooks = sum(1 for s in payload["segments"] if s["category"] == "hook_15s")
        print(f"built {src['id']}: {len(payload['segments'])} segmenti ({hooks} hook)")

    if args.build_only:
        return 0

    for src in SPECS:
        vid = src["id"]
        submission = load(JOB_DIR / f"submission.{vid}.json") or {}
        job_id = submission.get("job_id")
        if job_id:
            existing = load(JOB_DIR / f"job.{vid}.latest.json") or {}
            if (existing.get("status") or "") in {"SUCCEEDED", "INDEX_PENDING"}:
                print(f"skip {vid}: already {existing.get('status')} ({job_id})")
                continue
        if not job_id:
            ack = http(
                "POST",
                "/api/clips/process",
                payloads[vid],
                {"Idempotency-Key": f"de-gennaro-ponte3-20261204-{vid}-v1"},
            )
            job_id = ack.get("job_id")
            if isinstance(job_id, dict):
                job_id = job_id.get("id")
            if not job_id:
                raise SystemExit(f"no job_id in ACK for {vid}: {ack}")
            save(
                JOB_DIR / f"submission.{vid}.json",
                {"video_id": vid, "job_id": job_id,
                 "requested": len(payloads[vid]["segments"]), "ack": ack},
            )
            print(f"submitted {vid}: {job_id} ({len(payloads[vid]['segments'])} clip)")
        if args.no_wait:
            continue
        body = poll(job_id, vid, args.timeout, args.interval)
        status = body.get("status") or (body.get("job") or {}).get("status")
        print(f"{vid}: {status} ({job_id})")
        write_results(src, body)
        if status != "SUCCEEDED":
            print(f"{vid} ended {status}; stopping the sequence", file=sys.stderr)
            return 1

    manifest = {
        "date": "2026-12-04",
        "project": "De Gennaro",
        "kind": "clip_extract",
        "destination_folder_id": FOLDER_ID,
        "sources": [],
    }
    for src in SPECS:
        res = load(JOB_DIR / f"results.{src['id']}.json") or {}
        manifest["sources"].append({
            "video_id": src["id"],
            "title": src["title"],
            "url": f"https://www.youtube.com/watch?v={src['id']}",
            "requested": res.get("requested"),
            "processed": res.get("processed"),
            "failed": res.get("failed"),
            "with_drive_file": res.get("with_drive_file"),
            "job_id": res.get("job_id"),
            "job_status": res.get("job_status"),
        })
    for key in ("requested", "processed", "failed", "with_drive_file"):
        manifest[key] = sum(s.get(key) or 0 for s in manifest["sources"])
    save(JOB_DIR / "manifest.json", manifest)
    print(json.dumps(manifest, indent=2, ensure_ascii=False))
    return 0 if manifest["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
