"use strict";
/* --- langue : les textes sont écrits en français, EN (en.js) donne l'anglais. « {0} » y remplace une partie variable. --- */
const LOC=UI=="fr"?"fr-FR":"en-US",PC=UI=="fr"?" %":"%";document.documentElement.lang=UI;
const EN_P=Object.keys(EN).filter(k=>k.includes("{0}")).map(k=>[RegExp("^"+k.split(/\{\d\}/).map(x=>x.replace(/[.*+?^${}()|[\]\\]/g,"\\$&")).join("([^]*?)")+"$"),EN[k]]),EN_C=new Map;
function T(s){
  if(UI=="fr"||typeof s!="string"||!/[a-zà-ÿ]/i.test(s))return s;
  const c=EN_C.get(s);if(c!=null)return c;
  const t=s.trim(),own=k=>Object.hasOwn(EN,k);let r;
  if(own(t))r=s.replace(t,()=>EN[t]);
  else{for(const[p,e]of EN_P){const m=t.match(p);if(m){r=e.replace(/\{(\d)(!?)\}/g,(_,i,x)=>x?T(m[+i+1]):m[+i+1]);break}}
    if(r==null)r=t.includes(" · ")?s.split(" · ").map(T).join(" · "):s}
  if(EN_C.size>3000)EN_C.clear();EN_C.set(s,r);return r}
const raw=s=>document.createTextNode(s??""); // noms choisis par l'utilisateur : jamais traduits
function h(tag,p={},...kids){
  const e=document.createElement(tag);
  for(const k in p){const v=p[k];
    if(k.startsWith("on"))e.addEventListener(k.slice(2),v);
    else if(k=="style")e.style.cssText=v;
    else{const w=/^(title|placeholder|alt|label|aria-label)$/.test(k)?T(v):v;if(k in e&&k!="list")e[k]=w;else if(w!=null)e.setAttribute(k,w)}}
  e.append(...kids.flat().filter(x=>x!=null&&x!==false).map(T));return e}
async function api(path,body){
  const r=await fetch(path,body?{method:"POST",body:body instanceof Blob?body:JSON.stringify(body)}:{});
  const j=await r.json();if(!r.ok)throw Error(T(j.error||"Erreur"));return j}

/* ---------- Rendu d'un élément (overlay et éditeur) ---------- */
const url=s=>"/"+s.split("/").map(encodeURIComponent).join("/");
/* --- valeurs des textes --- */
const MOIS={fr:["janvier","février","mars","avril","mai","juin","juillet","août","septembre","octobre","novembre","décembre"],en:["January","February","March","April","May","June","July","August","September","October","November","December"]};
const JOURS={fr:["dimanche","lundi","mardi","mercredi","jeudi","vendredi","samedi"],en:["Sunday","Monday","Tuesday","Wednesday","Thursday","Friday","Saturday"]};
const p2=n=>String(n).padStart(2,"0");
// JJJJ jour, JJ/J numéro, MMMM mois, MMM abrégé, MM/M numéro, AAAA/AA année, HH/H heures, mm minutes, ss secondes
function dater(f,en,d=new Date){const l=en?"en":"fr",m=MOIS[l][d.getMonth()];
  return f.replace(/JJJJ|JJ|J|MMMM|MMM|MM|M|AAAA|AA|HH|H|mm|ss/g,k=>({JJJJ:JOURS[l][d.getDay()],JJ:p2(d.getDate()),J:d.getDate(),MMMM:m,MMM:m.length>5?m.slice(0,3)+(en?"":"."):m,MM:p2(d.getMonth()+1),M:d.getMonth()+1,AAAA:d.getFullYear(),AA:p2(d.getFullYear()%100),HH:p2(d.getHours()),H:d.getHours(),mm:p2(d.getMinutes()),ss:p2(d.getSeconds())})[k])}
const duree=s=>{s=Math.floor(s||0);return Math.floor(s/3600)+":"+p2(Math.floor(s/60)%60)+":"+p2(s%60)};
const chance=(n,odds)=>odds?((1-Math.pow(1-1/odds,n))*100).toLocaleString(LOC,{maximumFractionDigits:1})+PC:"–";
const parHeure=x=>x.elapsed>=60&&x.timed?Math.round(x.timed/x.elapsed*3600):"–";
const VARS={compteur:x=>x.count,nom:x=>x.name,pokemon:x=>x.pokemon||"",taux:x=>x.odds?"1/"+x.odds:"–",chance:x=>chance(x.count,x.odds),duree:x=>duree(x.elapsed),parheure:parHeure,zone:x=>x.zone?.name||"",total:x=>x.total??x.count,
  date:(x,e)=>dater("JJ MMMM AAAA",e.dateEn),heure:()=>dater("HH:mm:ss"),heures:()=>dater("HH"),minutes:()=>dater("mm"),secondes:()=>dater("ss"),
  jour:()=>dater("JJ"),nomjour:(x,e)=>dater("JJJJ",e.dateEn),mois:(x,e)=>dater("MMMM",e.dateEn),nummois:()=>dater("MM"),annee:()=>dater("AAAA")};
VARS.proba=VARS.taux; // ancien nom
for(const[en,fr]of Object.entries({count:"compteur",name:"nom",rate:"taux",odds:"chance",duration:"duree",perhour:"parheure",area:"zone",time:"heure",hours:"heures",seconds:"secondes",day:"jour",weekday:"nomjour",month:"mois",monthnum:"nummois",year:"annee"}))VARS[en]=VARS[fr];
const HORLOGE=/\{(date|heures?|minutes|secondes|jour|nomjour|mois|nummois|annee|time|hours|seconds|day|weekday|month|monthnum|year)\}/;
const fill=(t,x,e={})=>t.replace(/\{(\w+)\}/g,(m,k)=>VARS[k]?VARS[k](x,e):m);
const rgba=(c,o)=>{const n=parseInt((c||"#000000").slice(1),16);return`rgba(${n>>16},${n>>8&255},${n&255},${o})`};
// image d'un Pokémon dans une zone : le style choisi, sinon HOME
function slotSrc(id,pack){const b=id.split("-")[0];for(const[p,i]of[[pack||"icones-7",id],[pack||"icones-7",b],["other-home",id],["other-home",b]]){const k=CAT?.packs.find(x=>x.id==p);if(k?.kinds.n?.set.has(i))return`sprite/${p}/n/${i}`}return""}
function contour(n,c){ // contour fidèle à la silhouette de l'image
  const d=(x,y)=>`drop-shadow(${x}px ${y}px 0 ${c})`;return n>0?[d(n,0),d(-n,0),d(0,n),d(0,-n)].join(" "):""}
const maj=(s,e)=>e.upper?s.toLocaleUpperCase(LOC):s;
// « lvl » ou « lvl {niveau} » : le niveau est ajouté s'il manque
const niveauRep=(t,n)=>{t=(t||"lvl").trim();const r=t.replace(/\{(niveau|level)\}/g,n);return r==t?t+" "+n:r};
const ombre=e=>!e.shadow?0:e.type=="texte"||e.type=="zone"?Math.max(2,Math.round(e.size/18)):e.smooth?4:Math.max(1,Math.round(e.scale));
const police=e=>`font-family:"${(e.font||"Arial").replace(/["\\;{}]/g,"")}",Arial,sans-serif;font-weight:${e.bold?700:400};`;
// texte en deux couches : contour derrière, dégradé devant
const calque=()=>h("div",{className:"cq"},h("span",{className:"tl"}),h("span",{className:"tf"}));
function peindre(r,txt,e){const[a,b]=r.children;if(a.textContent!=txt)a.textContent=b.textContent=txt;
  a.style.webkitTextStroke=e.line>0?`${e.line*2}px ${e.lineCol||"#000000"}`:"0";a.style.visibility=e.line>0?"":"hidden";
  const c=e.color||"#ffffff",uni=!e.color2||e.color2.toLowerCase()==c.toLowerCase();b.className=uni?"tu":"tf";b.style.color=uni?c:"";b.style.backgroundImage=uni?"none":`linear-gradient(${c} 20%,${e.color2} 85%)`}
class Item{
  constructor(){this.el=h("div",{className:"it"});this.box=h("div",{className:"bx"});this.el.append(this.box)}
  set(e,x){
    const s=this.el.style,t=e.type=="texte",ax=t?({left:0,right:100}[e.align]??50):50;
    s.left=e.x+"px";s.top=e.y+"px";s.opacity=e.opacity;s.display=e.hidden?"none":"";
    s.transformOrigin=ax+"% 100%";s.transform=`translate(-${ax}%,-100%) rotate(${e.rot}deg)`;
    this.box.className="bx"+(e.anim=="flotte"?" flotte":"");
    const o=ombre(e),sh=o?`drop-shadow(${o}px ${o}px 0 #0008)`:""; // ombre nette : pas de halo tranché au bord ni de bandes en mode Point
    const B=this.box.style,bg=t||e.type=="zone";
    B.background=bg&&e.bgOp>0?rgba(e.bg,e.bgOp):"";B.padding=bg&&e.pad>0?`${e.pad*.6}px ${e.pad}px`:"";
    if(t){
      const al={left:"start",right:"end"}[e.align]||"center";
      if(!this.tx){this.tx=h("div",{className:"tx"});this.rows=[];this.box.replaceChildren(this.tx)}
      this.tx.style.cssText=`justify-items:${al};text-align:${e.align||"center"};filter:${sh||"none"};${police(e)}`;
      const L=(maj(fill(e.text,x,e),e)||" ").split("\n");
      while(this.rows.length<L.length){const r=calque();this.rows.push(r);this.tx.append(r)}
      while(this.rows.length>L.length)this.rows.pop().remove();
      L.forEach((l,i)=>{const r=this.rows[i];r.style.fontSize=(i==0&&L.length>1&&e.first?e.first/100:1)*e.size+"px";peindre(r,l||" ",e)});
    }else if(e.type=="zone"){
      const z=x.zone||{name:T("Aucune zone choisie"),slots:[]},k=JSON.stringify([z,e,!!CAT]);
      if(!CAT)catalogue().catch(()=>{});
      if(k!=this.zk){this.zk=k;const ic=Math.max(1,Math.round(e.scale)),T=(s,f)=>{const r=calque();r.style.fontSize=e.size*f+"px";peindre(r,s,e);return r};
        const g=h("div",{className:"zg",style:`grid-template-columns:repeat(${Math.max(1,e.cols||2)},auto);gap:${e.size*.25}px ${e.size*.9}px`},z.slots.map(s=>{const src=slotSrc(s.id,e.pack);
          return h("div",{className:"zs",style:`gap:${e.size*.3}px`},src?h("img",{src:url(src),alt:"",style:src.includes("/icones")?`width:${40*ic}px;height:${30*ic}px;margin:${-9*ic}px ${-4*ic}px 0`:`height:${30*ic}px`}):null,T(s.pct.toLocaleString(LOC,{maximumFractionDigits:1})+PC,1))}));
        const rep=z.repel>0&&!e.noRepel?h("div",{className:"zs",style:`gap:${e.size*.3}px`},e.repelIcon=="sans"?null:h("img",{src:"/objet/"+(e.repelIcon||"repel"),alt:"",style:(k=>`width:${30*k}px;height:${30*k}px;margin:${-4*k}px ${-3*k}px`)(ic*(e.first||100)/100)}),T(maj(niveauRep(e.text,z.repel),e),(e.first||100)/100)):null;
        this.box.replaceChildren(h("div",{className:"zo",style:police(e)+`gap:${e.size*.35}px;filter:${sh||"none"}`},e.noTitle?null:T(maj(z.name,e),1.15),e.repelUp?rep:null,g,e.repelUp?null:rep))}
    }else{
      if(!this.img){this.img=h("img",{alt:"",draggable:false,onload:()=>this.fit()});this.box.replaceChildren(this.img)}
      this.scale=e.scale;if(this.src!=e.src){this.src=e.src;this.img.src=url(e.src)}
      this.img.style.imageRendering=e.smooth?"auto":"pixelated";this.img.style.transform=e.flip?"scaleX(-1)":"";
      this.box.style.filter=[contour(e.line,e.lineCol||"#ffffff"),sh].filter(Boolean).join(" ");this.fit()}
    if(e.anim=="rebond"&&this.n!=null&&x.count>this.n){this.box.getAnimations().forEach(a=>a.cancel());
      this.box.animate([{transform:"scale(1)"},{transform:"scale(1.22)",offset:.35},{transform:"scale(.96)",offset:.7},{transform:"scale(1)"}],{duration:380,easing:"ease-out"})}
    this.n=x.count}
  fit(){const i=this.img;if(i?.naturalWidth){i.style.width=i.naturalWidth*this.scale+"px";i.style.height=i.naturalHeight*this.scale+"px"}}
}
const ITEM_CSS=`.it{position:absolute;white-space:pre;line-height:1.12}.bx{display:grid;transform-origin:50% 100%}.bx>*{grid-area:1/1}.tx,.zo{display:grid;font-variant-numeric:tabular-nums}.zo{justify-items:center}.cq{display:grid}.cq>*{grid-area:1/1}.zg{display:grid}.zs{display:flex;align-items:center}.zs img{image-rendering:pixelated;width:auto}.bx img{display:block;max-width:none}
.tl{stroke-linejoin:round;paint-order:stroke;-webkit-text-fill-color:transparent}.tf{color:transparent;-webkit-background-clip:text;background-clip:text}
@keyframes fl{50%{transform:translateY(-10px)}}.flotte{animation:fl 2.4s ease-in-out infinite}`;

/* ---------- Choix d'un Pokémon par génération ---------- */
let CAT=null;
async function catalogue(){
  if(CAT)return CAT;const c=await(await fetch("/catalogue.json")).json();
  for(const p of c.packs)for(const k in p.kinds)p.kinds[k].set=new Set(p.kinds[k].ids.split(","));
  return CAT=c}
let LANG="";
// couleurs les plus présentes d'un sprite : sans le contour noir ni les blancs, éclaircies pour que le texte foncé reste lisible
const lum=c=>{const f=[1,3,5].map(i=>{const v=parseInt(c.slice(i,i+2),16)/255;return v<=.04045?v/12.92:((v+.055)/1.055)**2.4});return .2126*f[0]+.7152*f[1]+.0722*f[2]};
const lisible=c=>{let[t,s,v]=hsv(c);while(lum(c)<.26&&(v<1||s>0)){v<1?v=Math.min(1,v+.04):s=Math.max(0,s-.04);c=rvb(t,s,v)}return c};
async function couleursDe(src){
  const im=new Image;im.src=url(src);await im.decode();const k=Math.min(1,160/Math.max(im.naturalWidth,im.naturalHeight)),c=document.createElement("canvas");c.width=Math.max(1,im.naturalWidth*k);c.height=Math.max(1,im.naturalHeight*k);
  const g=c.getContext("2d",{willReadFrequently:true});g.drawImage(im,0,0,c.width,c.height);const d=g.getImageData(0,0,c.width,c.height).data,B={},gris={n:0,t:{}};let n=0;
  for(let i=0;i<d.length;i+=4){if(d[i+3]<128)continue;const x=hex2(d[i]&248,d[i+1]&248,d[i+2]&248),[t,s,v]=hsv(x);if(v<.25)continue;
    const b=s<.25?gris:(n++,B[Math.round(t/24)%15]??={n:0,t:{}});b.n++;b.t[x]=(b.t[x]||0)+1}
  const l=Object.values(B).sort((a,b)=>b.n-a.n).filter((b,i)=>i<4&&b.n>n*.1);if(!l.length||gris.n>n*6)l.unshift(gris);
  // dans chaque teinte, la nuance la plus fréquente, avec un léger avantage aux nuances vives
  return l.filter(b=>b.n).map(b=>({n:b.n,c:lisible(Object.entries(b.t).sort((p,q)=>q[1]*(.3+hsv(q[0])[1]*hsv(q[0])[2])-p[1]*(.3+hsv(p[0])[1]*hsv(p[0])[2]))[0][0])}))}
// tirage au hasard : plus une couleur est présente, plus elle a de chances
function tirer(l){let r=Math.random()*l.reduce((a,x)=>a+x.n,0);return(l.find(x=>(r-=x.n)<=0)||l[0])?.c}
const nomDe=(id,l=LANG)=>{const[n,...f]=id.split("-");return((l=="en"?CAT.en:CAT.names)[n]||(l=="en"?"No. ":"N° ")+n)+(f.length?` (${f.join("-")})`:"")};
const plain=s=>s.normalize("NFD").replace(/[\u0300-\u036f]/g,"").toLowerCase();
const GEN=["Tous les jeux","Génération 1","Génération 2","Génération 3","Génération 4","Génération 5","Génération 6","Génération 7","Génération 8","Génération 9"];
function lireSprite(src){const s=(src||"").split("/");return s[0]=="sprite"?{pack:s[1],kind:s[2],id:s[3]}:null}
// pick({src,scale,smooth,name}) est appelé au clic sur un sprite
// couleur : nuancier, code, et pipette sur tout l'écran. Le sélecteur du navigateur ne marche pas bien dans OBS.
const hex2=(r,g,b)=>"#"+[r,g,b].map(x=>Math.round(x).toString(16).padStart(2,"0")).join("");
function hsv(c){const[r,g,b]=[1,3,5].map(i=>parseInt(c.slice(i,i+2),16)/255),M=Math.max(r,g,b),d=M-Math.min(r,g,b);
  return[d?60*(M==r?((g-b)/d+6)%6:M==g?(b-r)/d+2:(r-g)/d+4):0,M?d/M:0,M]}
function rvb(t,s,v){const f=n=>{const k=(n+t/60)%6;return 255*(v-v*s*Math.max(0,Math.min(k,4-k,1)))};return hex2(f(5),f(3),f(1))}
function couleur(id,val,set,done){
  let[t,s,v]=hsv(val),open=false;
  const sw=h("button",{type:"button",id,className:"sw2",title:"Ouvrir le nuancier",style:"background:"+val,onclick:()=>{open=!open;pan.hidden=!open}}),
    hex=h("input",{value:val,maxLength:7,spellcheck:false,"aria-label":"Code couleur",oninput:e=>{let c=e.target.value.trim();if(c&&c[0]!="#")c="#"+c;if(/^#[0-9a-f]{6}$/i.test(c))apply(c.toLowerCase(),1)},onchange:done}),
    dot=h("i"),box=h("div",{className:"sv",tabIndex:0,role:"slider","aria-label":"Intensité et luminosité"},dot),
    hue=h("input",{type:"range",min:0,max:359,value:t,className:"hue","aria-label":"Teinte",oninput:e=>{t=+e.target.value;send()},onchange:done}),
    pan=h("div",{className:"pan",hidden:true},box,hue),err=h("span",{className:"err",role:"status",hidden:true});
  const look=()=>{box.style.backgroundColor=rvb(t,1,1);dot.style.left=s*100+"%";dot.style.top=(1-v)*100+"%"};
  const apply=(c,typed)=>{if(!typed)hex.value=c;[t,s,v]=(x=>x[1]?x:[t,x[1],x[2]])(hsv(c));hue.value=t;sw.style.background=c;look();set(c)};
  const send=()=>{const c=rvb(t,s,v);hex.value=c;sw.style.background=c;look();set(c)};
  box.onpointerdown=e=>{box.setPointerCapture(e.pointerId);const m=e=>{const r=box.getBoundingClientRect();s=Math.min(1,Math.max(0,(e.clientX-r.left)/r.width));v=1-Math.min(1,Math.max(0,(e.clientY-r.top)/r.height));send()};m(e);box.onpointermove=m;box.onpointerup=box.onpointercancel=()=>{box.onpointermove=null;done()}};
  box.onkeydown=e=>{const d={ArrowLeft:[-.02,0],ArrowRight:[.02,0],ArrowUp:[0,.02],ArrowDown:[0,-.02]}[e.key];if(d){e.preventDefault();s=Math.min(1,Math.max(0,s+d[0]));v=Math.min(1,Math.max(0,v+d[1]));send();done()}};
  const bt=h("button",{type:"button",title:"Choisir une couleur n'importe où à l'écran",onclick:async()=>{
    let on=true;bt.disabled=true;err.hidden=true;bt.textContent=T("Clique à l'écran (Échap : annuler)");
    (async()=>{while(on){try{const c=(await api("/api/pipette")).color;if(on&&c)bt.style.cssText=`opacity:1;box-shadow:inset 0 -7px 0 ${c}`}catch{}await new Promise(f=>setTimeout(f,80))}})();
    try{apply((await api("/api/pipette",{})).color);done()}catch(e){err.textContent=e.message;err.hidden=false}
    on=false;bt.disabled=false;bt.textContent=T("Pipette");bt.style.cssText=""}},"Pipette");
  look();return h("div",{className:"clr"},sw,hex,pan,bt,err)}
// jeux : nom, génération, sprites proposés par défaut. Les noms sont ceux des tables de rencontre.
const JEUX=[["Rouge",1,"gi-red-blue-transparent"],["Bleu",1,"gi-red-blue-transparent"],["Jaune",1,"gi-yellow-transparent"],["Or",2,"gii-gold-transparent"],["Argent",2,"gii-silver-transparent"],["Cristal",2,"gii-crystal-transparent"],["Rubis",3,"giii-ruby-sapphire"],["Saphir",3,"giii-ruby-sapphire"],["Émeraude",3,"giii-emerald"],["Rouge Feu",3,"giii-firered-leafgreen"],["Vert Feuille",3,"giii-firered-leafgreen"],["Diamant",4,"giv-diamond-pearl"],["Perle",4,"giv-diamond-pearl"],["Platine",4,"giv-platinum"],["Or HeartGold",4,"giv-heartgold-soulsilver"],["Argent SoulSilver",4,"giv-heartgold-soulsilver"],["Noir",5,"gv-black-white-animated"],["Blanc",5,"gv-black-white-animated"],["Noir 2",5,"gv-black-white-animated"],["Blanc 2",5,"gv-black-white-animated"],["X",6,"gvi-x-y"],["Y",6,"gvi-x-y"],["Rubis Oméga",6,"gvi-omega-ruby-alpha-sapphire"],["Saphir Alpha",6,"gvi-omega-ruby-alpha-sapphire"],["Soleil",7,"gvii-ultra-sun-ultra-moon"],["Lune",7,"gvii-ultra-sun-ultra-moon"],["Ultra-Soleil",7,"gvii-ultra-sun-ultra-moon"],["Ultra-Lune",7,"gvii-ultra-sun-ultra-moon"],["Let’s Go, Pikachu",7,"other-showdown"],["Let’s Go, Évoli",7,"other-showdown"],["Épée",8,"other-showdown"],["Bouclier",8,"other-showdown"],["Diamant Étincelant",8,"other-showdown"],["Perle Scintillante",8,"other-showdown"],["Légendes : Arceus",8,"other-home"],["Écarlate",9,"other-home"],["Violet",9,"other-home"],["Légendes : Z-A",9,"other-home"]];
const jeu=n=>JEUX.find(j=>j[0]==n);
function choixSprite(cur,pick,pack){
  let st={pack:"gv-black-white-animated",shiny:true,fem:false,q:""};
  try{Object.assign(st,JSON.parse(localStorage.getItem("sprite")||"{}"),{q:""})}catch{}
  if(pack)st.pack=pack;const c=lireSprite(cur);if(c){st.pack=c.pack;st.shiny=c.kind.includes("s");st.fem=c.kind.includes("f")}
  const root=h("div",{className:"pick"}),grid=h("div",{className:"grid"}),more=h("p",{className:"mut"});
  const draw=()=>{
    const p=CAT.packs.find(x=>x.id==st.pack)||CAT.packs[0];
    const k=(st.shiny&&p.kinds.s?"s":"")+(st.fem&&p.kinds.f?"f":"")||"n",set=p.kinds[k]?.set||new Set;
    const q=plain(st.q.trim()),deb=i=>plain(nomDe(i,"")).startsWith(q)||plain(nomDe(i,"en")).startsWith(q),all=[...set].filter(id=>!q||plain(nomDe(id,"")).includes(q)||plain(nomDe(id,"en")).includes(q)||id.split("-")[0]==q),lim=60;
    const sorted=q?all.sort((a,b)=>deb(b)-deb(a)):all;
    grid.replaceChildren(...sorted.slice(0,lim).map(id=>{
      const src=`sprite/${p.id}/${k}/${id}`,im=h("img",{src:url(src),alt:"",loading:"lazy"});
      return h("button",{type:"button",className:src==cur?"sel":"",title:nomDe(id),onclick:()=>{
        const go=()=>{const big=im.naturalHeight>130;cur=src;pick({src,name:nomDe(id),smooth:big,scale:big?Math.round(3000/im.naturalHeight)/10:3})};
        im.complete&&im.naturalHeight?go():im.addEventListener("load",go,{once:true});
        grid.querySelectorAll(".sel").forEach(b=>b.classList.remove("sel"));im.parentNode.classList.add("sel")}},im,h("span",{},nomDe(id)))}));
    more.textContent=T(!all.length?"Aucun sprite pour cette recherche dans ce jeu.":all.length>lim?`${lim} affichés sur ${all.length} : tape un nom ou un numéro.`:"");
    sh.disabled=!p.kinds.s;fe.disabled=!p.kinds.f;
    try{localStorage.setItem("sprite",JSON.stringify({pack:st.pack,shiny:st.shiny,fem:st.fem}))}catch{}};
  const sh=h("input",{type:"checkbox",checked:st.shiny,onchange:e=>{st.shiny=e.target.checked;draw()}}),fe=h("input",{type:"checkbox",checked:st.fem,onchange:e=>{st.fem=e.target.checked;draw()}});
  let t;catalogue().then(()=>{
    const sel=h("select",{"aria-label":"Jeu",onchange:e=>{st.pack=e.target.value;draw()}},[1,2,3,4,5,6,7,8,9,0].map(g=>h("optgroup",{label:GEN[g]},CAT.packs.filter(p=>p.gen==g).map(p=>h("option",{value:p.id,selected:p.id==st.pack},p.label)))));
    root.append(sel,h("input",{type:"search",placeholder:"Nom (français ou anglais) ou numéro","aria-label":"Chercher un Pokémon",oninput:e=>{st.q=e.target.value;clearTimeout(t);t=setTimeout(draw,150)}}),
      h("div",{className:"opts"},h("label",{className:"chk"},sh,"Shiny"),h("label",{className:"chk"},fe,"Femelle")),grid,more);draw()});
  return root}
const PICK_CSS=`.clr{display:grid;grid-template-columns:38px 1fr;gap:4px}.clr button{grid-column:1/-1;font-size:12px;min-height:30px;padding:4px}.clr input{min-width:0}.clr .sw2{grid-column:auto;min-height:36px;border:1px solid var(--line)}.clr .pan,.clr .err{grid-column:1/-1}.sv{position:relative;height:110px;border-radius:5px;cursor:crosshair;touch-action:none;background-image:linear-gradient(transparent,#000),linear-gradient(90deg,#fff,transparent)}.sv i{position:absolute;width:12px;height:12px;margin:-6px;border:2px solid #fff;border-radius:50%;box-shadow:0 0 0 1px #000;pointer-events:none}.clr .hue{width:100%;-webkit-appearance:none;appearance:none;height:14px;min-height:14px;margin:7px 0 3px;border-radius:7px;background:linear-gradient(90deg,red,#ff0,#0f0,#0ff,#00f,#f0f,red)}.hue::-webkit-slider-thumb{-webkit-appearance:none;width:10px;height:20px;border-radius:3px;background:#fff;box-shadow:0 0 0 1px #000}
.pick{display:grid;gap:7px}.pick .opts{display:flex;gap:16px}.pick .opts .chk{margin:0}.pick p{margin:0}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(78px,1fr));gap:4px;max-height:300px;overflow:auto;background:#14161b;border-radius:5px;padding:4px}
.grid button{padding:4px 2px;display:grid;justify-items:center;align-content:end;height:84px;background:none;font-size:11px;overflow:hidden}.grid button:hover{background:var(--field)}.grid button.sel{outline:2px solid var(--go);outline-offset:-2px}
.grid img{max-width:64px;height:56px;object-fit:contain;image-rendering:pixelated}.grid.soc{grid-template-columns:repeat(auto-fill,minmax(132px,1fr))}.grid.soc button{height:70px}.grid.soc img{width:auto;height:auto;max-width:none}
.grid span{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}`;
const TAB_CSS=`.tabs{display:flex;flex-wrap:wrap;gap:2px;font-size:13px;margin:-10px -10px 12px;padding:6px 10px 0;background:#14161b}.tabs a{padding:8px 7px;color:var(--mut);text-decoration:none;border-radius:6px 6px 0 0}.tabs a.up{background:var(--go);color:#06210f;font-weight:600;border-radius:6px;padding:4px 8px;margin:4px 0 4px auto}.tabs a:hover{color:var(--fg)}.tabs a[aria-current]{background:var(--bg);color:var(--fg);font-weight:600}`;
// nouvelle version : signalée dans tous les onglets
let MAJ=null;if(!/^\/(element|overlay)$/.test(location.pathname))fetch("/api/maj").then(r=>r.json()).then(m=>{MAJ=m;const n=document.querySelector(".tabs");if(m.next&&m.ready!=m.next&&n&&location.pathname!="/"&&!n.querySelector(".up"))n.append(h("a",{href:"/",className:"up"},"Mise à jour disponible"))}).catch(()=>{});
const tabs=cur=>h("nav",{className:"tabs"},[["shasses","/","Shasses"],["overlay","/editeur","Overlay"],["consoles","/consoles","Consoles"],["parametres","/parametres","Paramètres"],["credits","/credits","Crédits"]].map(([k,u,t])=>h("a",{href:u,"aria-current":k==cur?"page":null},t)),MAJ?.next&&MAJ.ready!=MAJ.next&&cur!="shasses"?h("a",{href:"/",className:"up"},"Mise à jour disponible"):null);
document.head.append(h("style",{},ITEM_CSS+PICK_CSS+TAB_CSS));
