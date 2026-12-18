#!/usr/bin/env python3
"""Editoriali batch Pier Silvio Berlusconi 2026-12-18 (finestre scelte a mano)."""
import json, pathlib, re, unicodedata

HERE = pathlib.Path(__file__).resolve().parent
SRC = json.loads((HERE / "sources.json").read_text())["piersilvio"]
PREFIX = "20261218-clips-"
PSB = ["Pier Silvio Berlusconi"]
HOST = ["Intervistatore"]

def mmss(sec):
    t=int(round(sec)); return f"{t//60:02d}:{t%60:02d}"

def parse(ts):
    a,b=ts.split(":"); return int(a)*60+int(b)

def norm(s):
    s=unicodedata.normalize("NFKD", s.lower())
    return "".join(c for c in s if not unicodedata.combining(c))

STOP=set("a ad al alla alle allo anche avere che chi ci con come cosa da dal dalla dei del della delle dello di dove essere era erano gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello no noi non o od ogni per perche piu quale quali quando quello questa questo se sei si sia siamo siete sono su sul sulla sulle suo sua tra fra tu un una uno vi voi e ed ai pero quindi allora ecco direi dice detto fatto fare fa stato stata stati state viene vengono cioe beh".split())

def window_text(cues, s, e):
    parts=[]
    for c in cues:
        if c["end_ms"]/1000.0 > s and c["start_ms"]/1000.0 < e:
            parts.append(c["text"].strip())
    return re.sub(r"\s+"," "," ".join(parts)).strip()

SPECS={
"-OQ0dR49_S0":{
 "clips":[
  ("00:05","00:19","Il 2025 è l'anno in cui si è realizzata la televisione paneuropea",PSB),
  ("00:20","00:34","Dopo 7 anni di lavoro abbiamo realizzato la dimensione da multinazionale",PSB),
  ("00:37","00:51","Siamo l'unica multinazionale italiana nel mondo dei media",PSB),
  ("01:09","01:23","Il sogno di mio padre trasformato in realtà, ma il lavoro sarà durissimo",PSB),
  ("02:33","02:47","Mancano le regole: le multinazionali digitali non pagano le stesse tasse",PSB),
  ("03:06","03:20","In controtendenza: assumiamo 250 giovani sotto i 30 anni",PSB),
  ("04:13","04:27","Per il terzo anno gli ascolti Mediaset più alti del servizio pubblico",PSB),
  ("04:29","04:43","La Ruota della Fortuna è un fenomeno senza precedenti",PSB),
  ("05:01","05:15","Le piattaforme offrono prodotti freddi e precotti",PSB),
  ("05:33","05:47","La televisione generalista è come un piatto cucinato in casa",PSB),
  ("07:10","07:24","Operiamo in sei paesi, tanto coraggio e fiducia",PSB),
  ("09:21","09:35","L'augurio: un anno felice con l'amore dei vostri cari",PSB),
 ],
 "hooks":[
  ("01:27","01:41","Il mondo dei media è sotto pressione, la televisione è sotto stress",PSB),
  ("06:24","06:38","L'informazione è il pezzo più importante, è calda e legata al territorio",PSB),
 ],
 "micro":[
  ("07:58","08:12","Mi auguro che in Europa ci sia più consapevolezza e cooperazione",PSB),
  ("08:49","09:03","Se l'industria va in difficoltà, a cascata fanno fatica le famiglie",PSB),
 ],
},
"7rj-ejBdgzQ":{
 "clips":[
  ("00:02","00:16","Mediaset è un caso unico: leader in Spagna e presenza in Germania",PSB),
  ("00:34","00:48","Il mercato pubblicitario è passato da 10 a 6 miliardi: perso il 40%",PSB),
  ("00:50","01:04","Nonostante il web siamo riusciti a investire e crescere",PSB),
  ("01:07","01:21","Intrattenimento, informazione e fiction gratis, senza canone né abbonamenti",PSB),
  ("01:23","01:36","Semestrale: ricavi, risultato operativo e utile tutti in crescita",PSB),
  ("01:41","01:55","Il titolo cresce più della media dei broadcaster europei",PSB),
  ("01:56","02:10","990.000 licenziamenti nel settore, noi assumiamo under 30 e donne",PSB),
 ],
 "hooks":[
  ("00:19","00:33","Tutto parte dall'Italia e il mercato della pubblicità ha perso il 40%",PSB),
  ("02:12","02:26","Nuove assunzioni concentrate su under 30 e donne",PSB),
 ],
 "micro":[
  ("01:36","01:41","Posizione finanziaria netta migliorata di 240 milioni",PSB),
  ("02:28","02:34","Mediaset sta creando nuova occupazione",PSB),
 ],
},
"2hQ76lItZTs":{
 "clips":[
  ("00:03","00:17","L'OPA su ProSiebenSat è un passo decisivo verso un broadcaster paneuropeo",PSB),
  ("00:22","00:36","Non è una mossa finanziaria: noi non siamo dei rider",PSB),
  ("00:37","00:51","Forti motivazioni industriali: vogliamo imprimere la strategia in Germania",PSB),
  ("00:53","01:07","Italia e Spagna: risultati migliori degli altri competitor in Europa",PSB),
  ("01:09","01:23","Un'azienda italiana che si espande all'estero: orgoglio per il Paese",PSB),
  ("02:01","02:15","Mai ricevuto finanziamenti pubblici: facciamo tutto con le nostre forze",PSB),
  ("02:49","03:03","Un bel segnale politico: il primo vero gruppo media europeo",PSB),
 ],
 "hooks":[
  ("01:26","01:40","Un progetto ambizioso sul primo mercato d'Europa: la Germania",PSB),
  ("02:17","02:31","Davano la TV per morta, altro che morta",PSB),
 ],
 "micro":[
  ("00:17","00:22","Un progetto a cui lavoriamo da alcuni anni",PSB),
  ("01:42","01:56","In un settore iper competitivo dominato dai giganti del web",PSB),
 ],
},
"mur_zdOzDWY":{
 "clips":[
  ("00:06","00:20","Risultati ottimi in Italia tra televisione e digital",PSB),
  ("00:24","00:38","Siamo più avanti di tutti gli altri broadcaster in Europa",PSB),
  ("00:42","00:56","Ragazzi, è veramente tosta: da azienda nazionale a multinazionale",PSB),
  ("01:15","01:29","Integrazione e sinergie con una velocità superiore alle attese",PSB),
  ("02:03","02:17","L'85-90% della torta pubblicitaria va a pochi giganti globali",PSB),
  ("02:22","02:36","Una battaglia non solo di dati ma valoriale ed etica",PSB),
  ("02:54","03:08","Grande rischio ma grandissima opportunità",PSB),
  ("04:13","04:27","Il risultato operativo dell'area entertainment è 3,5 volte quello del 2025",PSB),
 ],
 "hooks":[
  ("01:47","02:01","In un mercato abbastanza assurdo per le quote di torta pubblicitaria",PSB),
  ("03:27","03:41","Un click è un click: noi portiamo un valore diverso",PSB),
 ],
 "micro":[
  ("03:11","03:25","La creazione di una piattaforma unica non è solo tecnologia",PSB),
  ("04:30","04:44","Economia stagnante in Germania, inflazione, caro energia",PSB),
 ],
},
"9kH7gpoJhmc":{
 "clips":[
  ("00:03","00:17","Un nuovo passo nel percorso di crescita di MFE MediaForEurope",PSB),
  ("00:19","00:33","Pier Silvio riunisce il management per il nuovo modello organizzativo",PSB),
  ("00:51","01:05","Presente in sei paesi, il gruppo deve continuare a crescere",PSB),
  ("01:07","01:21","Linea di comando più snella e crescita delle giovani risorse",PSB),
  ("01:23","01:37","È l'inizio di una nuova Mediaset",PSB),
  ("01:37","01:51","La forza è una chiglia molto più grossa per affrontare le tempeste",PSB),
  ("01:59","02:13","Crediamo nella forza della televisione, prodotto forte e moderno",PSB),
  ("02:15","02:29","Dopo la nuova strategia adeguiamo l'organizzazione",PSB),
  ("02:32","02:46","Parola d'ordine: azione, azione, azione",PSB),
  ("02:55","03:09","Vi chiedo di avere fame, perché noi siamo Mediaset",PSB),
 ],
 "hooks":[
  ("00:34","00:48","L'obiettivo è rendere il gruppo più tempestivo ed efficace",PSB),
  ("01:41","01:55","Siamo prima di tutto editori televisivi",PSB),
 ],
 "micro":[
  ("01:51","01:59","Affrontare anche delle tempeste importanti",PSB),
  ("02:46","02:53","Tutti insieme: noi continuiamo ad avere fame",PSB),
 ],
},
}

def build(vid,cfg):
    idx=SRC["urls"].index(f"https://www.youtube.com/watch?v={vid}")
    cues=json.loads((HERE/f"transcripts/piersilvio/{vid}.json").read_text())["cues"]
    ed={"group":"piersilvio","video_url":f"https://www.youtube.com/watch?v={vid}",
        "title":SRC["titles"][idx],"channel":SRC["channels"][idx],
        "celebrity":SRC["celebrity"],"editorial_topics":SRC["editorial_topics"],
        "speakers":[],"mentioned_people":SRC["appearances"],
        "folder_id":SRC["folder_id"],"subfolder_name":f"{PREFIX}{vid}",
        "max_clip":SRC["max_clip"]}
    for kind,idkey in (("clips","clip_id"),("hooks","hook_id"),("micro","micro_id")):
        items=[]; seen=[]
        for i,(st,en,topic,speakers) in enumerate(cfg[kind],1):
            s,e=parse(st),parse(en); dur=e-s
            if dur<4 or dur>14: raise SystemExit(f"{vid} {kind} {st}-{en}: {dur}s fuori [4,14]")
            txt=window_text(cues,s,e)
            if not txt: raise SystemExit(f"{vid} {kind} {st}-{en}: testo vuoto")
            for (ps,pe) in seen:
                if s < pe and ps < e: raise SystemExit(f"{vid} {kind} {st}-{en} sovrapposto a {ps}-{pe}")
            seen.append((s,e))
            kw=[]
            for w in re.findall(r"[A-Za-zÀ-ÿ0-9]{4,}", topic+" "+txt):
                lw=norm(w)
                if lw in STOP or lw.isdigit() or lw in [norm(x) for x in kw]: continue
                kw.append(w.lower())
                if len(kw)>=12: break
            base=[w.lower() for w in re.findall(r"[A-Za-zÀ-ÿ0-9]{3,}", " ".join(SRC["editorial_topics"]))]
            vec=" ".join(dict.fromkeys(kw+base))
            items.append({idkey:i,"start":mmss(s),"end":mmss(e),"topic":topic,
                          "vector_description":vec,"summary":txt[:600],"speakers":speakers})
        ed[kind]=items
    return ed

def main():
    out=HERE/"editorial"; out.mkdir(exist_ok=True)
    for vid,cfg in SPECS.items():
        ed=build(vid,cfg)
        (out/f"piersilvio-{vid}.json").write_text(json.dumps(ed,ensure_ascii=False,indent=1)+"\n")
        print(vid,len(ed["clips"]),len(ed["hooks"]),len(ed["micro"]))

if __name__=="__main__": main()
