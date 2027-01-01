# Tables de rencontre (PokeAPI) -> ui/rencontres.json. Chaque emplacement est gardé avec son taux, ses niveaux et ses
# conditions, pour recalculer les pourcentages (heure, saison, essaim, radar, radio, repousse, talents).
import csv,json,collections,sys,itertools
D=sys.argv[1];r=lambda f:list(csv.DictReader(open(f"{D}/{f}.csv")))
M={"walk":"Hautes herbes / marche","dark-grass":"Herbes sombres","grass-spots":"Herbes qui bougent","cave-spots":"Nuages de poussière","bridge-spots":"Ombres volantes","surf":"Surf","surf-spots":"Surf, remous","bubbling-spots":"Remous","old-rod":"Canne","good-rod":"Super Canne","super-rod":"Méga Canne","super-rod-spots":"Méga Canne, remous","rock-smash":"Éclate-Roc","headbutt":"Coup d'Boule","headbutt-low":"Coup d'Boule (rare)","headbutt-normal":"Coup d'Boule","headbutt-high":"Coup d'Boule (fréquent)","yellow-flowers":"Fleurs jaunes","purple-flowers":"Fleurs violettes","red-flowers":"Fleurs rouges","rough-terrain":"Terrain accidenté","horde":"Horde","hidden-grotto":"Trouée cachée","overworld":"Visible sur la carte","overworld-water":"Visible sur l'eau","overworld-flying":"Visible en vol"}
ORD=list(M)
G=[("red",1),("blue",1),("yellow",1),("gold",2),("silver",2),("crystal",2),("ruby",3),("sapphire",3),("emerald",3),("firered",3),("leafgreen",3),("diamond",4),("pearl",4),("platinum",4),("heartgold",4),("soulsilver",4),("black",5),("white",5),("black-2",5),("white-2",5),("x",6),("y",6),("omega-ruby",6),("alpha-sapphire",6),("sun",7),("moon",7),("ultra-sun",7),("ultra-moon",7),("lets-go-pikachu",7),("lets-go-eevee",7),("sword",8),("shield",8)]
# conditions proposées à l'utilisateur : clé -> (nom, valeurs). La première valeur est celle par défaut.
C=[("time","Moment",[("time-day","Jour"),("time-morning","Matin"),("time-night","Nuit")]),
("season","Saison",[("season-spring","Printemps"),("season-summer","Été"),("season-autumn","Automne"),("season-winter","Hiver")]),
("swarm","Essaim",[("swarm-no","Non"),("swarm-yes","Oui")]),
("radar","Poké Radar",[("radar-off","Non"),("radar-on","Oui")]),
("radio","Radio",[("radio-off","Éteinte"),("radio-hoenn","Hoenn"),("radio-sinnoh","Sinnoh")]),
("slot2","Cartouche GBA",[("slot2-none","Aucune"),("slot2-ruby","Rubis"),("slot2-sapphire","Saphir"),("slot2-emerald","Émeraude"),("slot2-firered","Rouge Feu"),("slot2-leafgreen","Vert Feuille")])]
VAL={v:(ci,vi) for ci,(_,_,vs) in enumerate(C) for vi,(v,_) in enumerate(vs)}
ver={x["identifier"]:x["id"] for x in r("versions")};vn={x["version_id"]:x["name"] for x in r("version_names") if x["local_language_id"]=="5"}
gi={ver[g]:i for i,(g,_) in enumerate(G)}
cv={x["id"]:(x["encounter_condition_id"],x["identifier"],x["is_default"]=="1") for x in r("encounter_condition_values")}
cm=collections.defaultdict(list)
for x in r("encounter_condition_value_map"): cm[x["encounter_id"]].append(cv[x["encounter_condition_value_id"]])
mid={x["id"]:x["identifier"] for x in r("encounter_methods")};sl={x["id"]:(mid[x["encounter_method_id"]],int(x["rarity"] or 0),int(x["slot"] or 0)) for x in r("encounter_slots")}
B=collections.defaultdict(list)
for x in r("encounters"):
    m,q,n=sl[x["encounter_slot_id"]]
    if x["version_id"] not in gi or m not in M: continue
    cat=collections.defaultdict(list)
    for c in cm.get(x["id"],()): cat[c[0]].append(c)
    keep=True;cond=collections.defaultdict(list)
    for vs in cat.values():
        if vs[0][1] in VAL:
            for v in vs: cond[VAL[v[1]][0]].append(VAL[v[1]][1])
        elif not any(v[2] for v in vs): keep=False # condition rare (événement, objet…) : ignorée
    if keep: B[(gi[x["version_id"]],x["location_area_id"],m)].append((n,x["pokemon_id"],q,int(x["min_level"]),int(x["max_level"]),tuple(sorted((k,tuple(sorted(set(v)))) for k,v in cond.items()))))
def total(rows,sel): return sum(q for _,_,q,_,_,c in rows if all(sel.get(k,0) in v for k,v in c))
T={};ok=ko=0;raw={}
for (g,a,m),L in B.items():
    L=sorted(set(L));has=sorted({k for x in L for k,_ in x[5]})
    if total(L,{})!=100 and not any(total(L,dict(zip(has,c)))==100 for c in itertools.product(*[range(len(C[k][2])) for k in has])): ko+=1;continue
    ok+=1;raw[(G[g][0],a,m)]=L
    T.setdefault((a,m,tuple((p,q,lo,hi,c) for n,p,q,lo,hi,c in L)),[]).append(g)
loc={x["id"]:x["identifier"] for x in r("locations")};ar={x["id"]:(x["location_id"],x["identifier"]) for x in r("location_areas")}
ln={};en={}
for l in("9","5"):
    for x in r("location_names"):
        if x["local_language_id"]==l and x["name"]:
            ln[x["location_id"]]=x["name"]
            if l=="9": en[x["location_id"]]=x["name"]
AN={"inside":"intérieur","outside":"extérieur","entrance":"entrée","outer-area":"zone extérieure","inner-area":"zone intérieure","main":"","area":"","north":"nord","south":"sud","east":"est","west":"ouest"}
ids=sorted({ar[a][0] for a,_,_ in T},key=int);li={k:i for i,k in enumerate(ids)}
# ligne : [pokémon, taux, niveau min, niveau max, conditions ?]
out=[[g,li[ar[a][0]],AN.get(ar[a][1],ar[a][1].replace("-"," ")),ORD.index(m),[[p,q,lo,hi]+([[[k,list(v)] for k,v in c]] if c else []) for p,q,lo,hi,c in rows]] for (a,m,rows),g in T.items()]
out.sort(key=lambda o:(o[1],o[2],o[3]))
used={x[0] for o in out for x in o[4]};ty=collections.defaultdict(set)
for x in r("pokemon_types"): ty[x["type_id"]].add(x["pokemon_id"])
if len(sys.argv)>2: json.dump(dict(games=[[vn.get(ver[g],g),n] for g,n in G],lieux=[ln.get(i,loc[i].replace("-"," ").title()) for i in ids],lieux_en=[en.get(i,loc[i].replace("-"," ").title()) for i in ids],methodes=[M[m] for m in ORD],conditions=[[n,[l for _,l in vs]] for _,n,vs in C],acier=sorted(ty["9"]&used,key=int),electrik=sorted(ty["13"]&used,key=int),tables=out),open(sys.argv[2],"w"),ensure_ascii=False,separators=(",",":"))
print("tables gardées:",ok,"écartées:",ko,"lignes:",len(out))
