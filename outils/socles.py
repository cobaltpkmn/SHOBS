# Découpe les petits socles d'une planche (taille d'origine, fond rendu transparent)
import sys,json,os,glob
from PIL import Image,ImageDraw
from collections import Counter
im=Image.open(sys.argv[1]).convert("RGBA");out=sys.argv[2];print(im.size,im.getpixel((770,30)))
T=[("jour","jour"),("apres-midi","après-midi"),("nuit","nuit")]
rows=[[(f"{a}-{t}",f"{l} {n}") for t,n in T] for a,l in(("herbe","Herbe"),("eau","Eau"),("chemin","Chemin"),("glace","Glace"),("rocaille","Rocaille"),("neige","Neige"),("sable","Sable"),("boue","Boue"),("chemin-mouille","Chemin mouillé"))]
rows+=[[("grotte","Grotte"),("interieur","Intérieur"),("aaron","Aaron")],[("terry","Terry"),("adrien","Adrien"),("lucio","Lucio")],[("cynthia","Cynthia"),("monde-distorsion","Monde Distorsion"),("tour","Tour de Combat")],[("usine","Usine de Combat"),("arcade","Arcade de Combat"),("chateau","Château de Combat")],[("hall","Hall de Combat")]]
res=[];sheet=Image.new("RGB",(3*400,len(rows)*110),(200,60,160))
for r,row in enumerate(rows):
    for c,(f,l) in enumerate(row):
        x,y=768+256*c,96*r
        a=im.crop((x,y+16,x+256,y+64));bg=a.getpixel((0,0))
        for p in((0,0),(255,0),(0,47),(255,47)):
            if a.getpixel(p)==bg: ImageDraw.floodfill(a,p,(0,0,0,0))
        a=a.crop(a.getbbox());al=Counter(p[3] for p in a.getdata())
        a.save(f"{out}/{f}.png");res.append([f+".png",l]);b=a.resize((a.width*3,a.height*3),0);sheet.paste(b,(c*400+5,r*110+5),b);print(f,a.size,dict(al))
json.dump(res,open(f"{out}/liste.json","w"),ensure_ascii=False)
sheet.save("/tmp/socles.png")
