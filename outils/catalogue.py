import subprocess,csv,io,json,urllib.request,re,collections,sys
out=sys.argv[1]
ls=subprocess.check_output("git -C /tmp/spr ls-tree -r --name-only HEAD sprites/pokemon",shell=True,text=True).split("\n")
by=collections.defaultdict(dict)
for p in ls:
    m=re.fullmatch(r"sprites/pokemon/?(.*?)/?([0-9]+(?:-[a-z0-9-]+)?)\.(png|gif|webp)",p)
    if m: by[m[1]][m[2]]=m[3]
V="versions/generation-"
P=[(1,"Rouge / Bleu",V+"i/red-blue/transparent"),(1,"Jaune",V+"i/yellow/transparent"),
(2,"Or",V+"ii/gold/transparent"),(2,"Argent",V+"ii/silver/transparent"),(2,"Cristal",V+"ii/crystal/transparent"),
(3,"Rubis / Saphir",V+"iii/ruby-sapphire"),(3,"Émeraude",V+"iii/emerald"),(3,"Émeraude (animé)",V+"iii/emerald/animated"),(3,"Rouge Feu / Vert Feuille",V+"iii/firered-leafgreen"),
(4,"Diamant / Perle",V+"iv/diamond-pearl"),(4,"Platine",V+"iv/platinum"),(4,"Platine (animé)",V+"iv/platinum/animated"),(4,"HeartGold / SoulSilver",V+"iv/heartgold-soulsilver"),(4,"HeartGold / SoulSilver (animé)",V+"iv/heartgold-soulsilver/animated"),
(5,"Noir / Blanc (animé)",V+"v/black-white/animated"),(5,"Noir / Blanc",V+"v/black-white"),
(6,"X / Y",V+"vi/x-y"),(6,"Rubis Oméga / Saphir Alpha",V+"vi/omega-ruby-alpha-sapphire"),
(7,"Ultra-Soleil / Ultra-Lune",V+"vii/ultra-sun-ultra-moon"),(7,"Let's Go",V+"vii/lets-go-pikachu-lets-go-eevee"),
(8,"Épée / Bouclier",V+"viii/sword-shield"),(8,"Diamant Étincelant / Perle Scintillante",V+"viii/brilliant-diamond-shining-pearl"),(8,"Légendes : Arceus",V+"viii/legends-arceus"),
(9,"Écarlate / Violet",V+"ix/scarlet-violet"),(9,"Légendes : Z-A",V+"ix/legends-za"),
(0,"3D animé (Showdown)","other/showdown"),(0,"Pokémon HOME","other/home")]
packs=[]
for g,l,p in P:
    k={}
    for key,s in(("n",""),("s","/shiny"),("f","/female"),("sf","/shiny/female")):
        d=by.get(p+s,{})
        if d:
            e=collections.Counter(d.values()).most_common(1)[0][0]
            ids=sorted((i for i in d if d[i]==e and i!="0"),key=lambda i:(int(i.split("-")[0]),i))
            k[key]=dict(e=e,ids=",".join(ids))
    print(g,l,{a:(b["e"],b["ids"].count(",")+1) for a,b in k.items()})
    if k: packs.append(dict(id=re.sub(r"[^a-z0-9]+","-",p.replace("versions/generation-","g")),gen=g,label=l,path=p,kinds=k))
U="https://raw.githubusercontent.com/PokeAPI/pokeapi/master/data/v2/csv/"
rd=lambda f:list(csv.DictReader(io.StringIO(urllib.request.urlopen(U+f).read().decode())))
names={r["pokemon_species_id"]:r["name"] for r in rd("pokemon_species_names.csv") if r["local_language_id"]=="5"}
forms={r["id"]:r for r in rd("pokemon_forms.csv")}
sp={r["id"]:r["species_id"] for r in rd("pokemon.csv")}
fid={}
for r in rd("pokemon_form_names.csv"):
    if r["local_language_id"]=="5": fid[r["pokemon_form_id"]]=r["pokemon_name"] or r["form_name"]
for i,f in forms.items():
    p=f["pokemon_id"]
    if int(p)>10000 and p not in names:
        b=names.get(sp.get(p),"?");n=fid.get(i,"")
        names[p]=n if b.lower() in n.lower() else f"{b} ({n or f['form_identifier']})"
used={i.split("-")[0] for p in packs for k in p["kinds"].values() for i in k["ids"].split(",")}
json.dump(dict(names={k:v for k,v in names.items() if k in used},packs=packs),open(out,"w"),ensure_ascii=False,separators=(",",":"))
print([names[i] for i in("499","585","10091","10100")],len(names))
