# Socles originaux en pixel art, dessinés par programme
from PIL import Image,ImageDraw
import random,math
W,H=112,42
def base(cols,edge,seed,mark=None):
    im=Image.new("RGBA",(W,H));p=im.load();r=random.Random(seed)
    a,b=W/2-4,12.5;cx,cy=W/2-.5,23.5
    for y in range(H):
        for x in range(W):
            j=.05*math.sin(x*.9+seed)+.03*math.sin(x*2.3)
            d=((x-cx)/a)**2+((y-cy)/b)**2
            d2=((x-cx)/a)**2+((y-cy-3)/b)**2
            if d<=1+j-.05:
                t=(y-cy)/b+.35*((x-cx)/a)+r.uniform(-.18,.18)
                c=cols[0] if d<.45 and t<.15 else cols[1] if t<.55 else cols[2]
                p[x,y]=c+(255,)
            elif d2<=1+j-.05: p[x,y]=edge+(255,)
    if mark: mark(im,r,a,b,cx,cy)
    return im
def inside(r,a,b,cx,cy,k=.8):
    while 1:
        x,y=r.uniform(-1,1),r.uniform(-1,1)
        if x*x+y*y<k: return int(cx+x*a),int(cy+y*b)
def blades(c1,c2,n,h):
    def f(im,r,a,b,cx,cy):
        d=ImageDraw.Draw(im)
        for x,y in sorted((inside(r,a,b,cx,cy) for _ in range(n)),key=lambda q:q[1]):
            for k in(-2,0,2): d.line((x+k,y-r.randint(h-2,h)+abs(k)//2,x+k//2,y),fill=(c1 if k else c2)+(255,))
    return f
def dots(cs,n,s=1):
    def f(im,r,a,b,cx,cy):
        d=ImageDraw.Draw(im)
        for _ in range(n):
            x,y=inside(r,a,b,cx,cy);d.ellipse((x-s*2,y-s,x+s*2,y+s),fill=r.choice(cs)+(255,))
    return f
def waves(c):
    def f(im,r,a,b,cx,cy):
        d=ImageDraw.Draw(im)
        for _ in range(12):
            x,y=inside(r,a,b,cx,cy,.6);w=r.randint(4,9);d.line((x-w,y,x+w,y),fill=c+(255,))
    return f
S={"herbe":base([(140,214,112),(110,190,92),(82,160,78)],(150,112,64),1,blades((70,146,70),(170,232,130),22,4)),
"hautes-herbes":base([(96,176,84),(78,152,72),(58,126,62)],(110,84,52),2,blades((40,104,52),(126,206,98),46,9)),
"sable":base([(244,222,160),(228,200,134),(206,174,108)],(160,126,76),3,dots([(214,184,118),(250,234,184)],16,0)),
"terre":base([(196,150,100),(174,128,82),(148,106,68)],(98,68,46),4,dots([(134,96,62),(212,170,120)],14,1)),
"roche":base([(168,166,178),(142,140,156),(114,112,132)],(76,72,92),5,dots([(100,98,118),(190,188,200)],12,1)),
"eau":base([(130,206,244),(92,176,230),(64,146,210)],(38,98,160),6,waves((206,240,255))),
"neige":base([(252,254,255),(230,240,250),(204,220,238)],(140,166,200),7,dots([(214,228,244),(255,255,255)],12,1)),
"nuit":base([(110,98,170),(86,76,146),(66,56,120)],(38,30,78),8,blades((56,46,108),(146,132,214),20,4)),
"ombre":None}
S["ombre"]=Image.new("RGBA",(W,H));ImageDraw.Draw(S["ombre"]).ellipse((4,11,W-5,36),fill=(0,0,0,120))
sheet=Image.new("RGB",(W*3*3,H*3*3),(60,110,130))
for i,(n,im) in enumerate(S.items()):
    im.save(f"ui/decor/{n}.png");b=im.resize((W*3,H*3),0);sheet.paste(b,((i%3)*W*3,(i//3)*H*3),b)
sheet.save("/tmp/decor.png")
