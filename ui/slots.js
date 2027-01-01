"use strict";
// Encounter Slots d'une shasse : le lieu, ses Pokémon et leurs taux. Tout reste un brouillon (e.z) jusqu'à « Enregistrer ».
let R=null;const imp={g:null,l:null,t:0,cond:{},ab:"",lvl:"",rep:false};
async function rencontres(){return R??=await(await fetch("/rencontres.json")).json()}
const nb=n=>String(Math.round(n*100)/100).replace(".",UI=="fr"?",":".");
const ic=id=>h("img",{className:"ic",src:url(slotSrc(id)||"decor/ombre.png"),alt:""});
/* --- calcul des pourcentages ---
   ligne : [pokémon, taux, niveau min, niveau max, conditions]. Chaque ligne est un emplacement du jeu. */
const LIEU=i=>(UI=="fr"?R.lieux:R.lieux_en)[i];
const gen=()=>R.games[imp.g]?.[1];
const talents=()=>{const g=gen(),em=R.games[imp.g]?.[0]=="Émeraude";return g>=4&&g<8||em}; // sans effet sur le terrain avant Émeraude
function calcul(t){
  const ok=t[4].filter(r=>(r[4]||[]).every(([k,v])=>v.includes(imp.cond[k]||0)));let n=ok.map(r=>r[1]);
  const base=n.reduce((a,b)=>a+b,0);if(!base)return{l:[],base,garde:0};n=n.map(x=>x/base);
  const type={statik:"electrik",magnet:"acier"}[imp.ab];
  if(type&&talents()){const m=ok.map(r=>R[type].includes(r[0])),k=m.filter(Boolean).length;if(k)n=n.map((x,i)=>x/2+(m[i]?1/k/2:0))} // une fois sur deux : un emplacement du type, au hasard
  const L=+imp.lvl||0,part=(r,f)=>{let s=0;for(let v=r[2];v<=r[3];v++)s+=f(v);return s/(r[3]-r[2]+1)};
  if(L&&imp.rep)n=n.map((x,i)=>x*part(ok[i],v=>v>=L?1:0));
  if(L&&imp.ab=="regard"&&talents())n=n.map((x,i)=>x*part(ok[i],v=>v<=L-5?.5:1));
  const garde=n.reduce((a,b)=>a+b,0),m=new Map;if(garde)n.forEach((x,i)=>{if(x>0){const p=ok[i][0],o=m.get(p)||{id:p,pct:0,lo:99,hi:0};o.pct+=x/garde*100;o.lo=Math.min(o.lo,ok[i][2]);o.hi=Math.max(o.hi,ok[i][3]);m.set(p,o)}});
  return{l:[...m.values()].sort((a,b)=>b.pct-a.pct),base,garde}}

function ajouterPoke(e,draw){const d=document.getElementById("dlg");d.replaceChildren(h("div",{className:"bar"},h("h2",{style:"margin:0;flex:1"},"Ajouter un Pokémon"),h("button",{onclick:()=>d.close()},"Fermer")),
  choixSprite("",p=>{d.close();const id=lireSprite(p.src).id;e.z.slots.push({id,pct:0});e.z.mod=1;draw();document.getElementById("pc"+(e.z.slots.length-1))?.select()}));d.showModal()}
// tableDe : la table du jeu choisie (lieu + type de rencontre)
const tablesDe=()=>imp.g==null||imp.l==null?[]:R.tables.filter(t=>t[1]==imp.l&&t[0].includes(imp.g));
// remplit la liste avec les taux du jeu ; « neuf » : on vient de choisir ce lieu
function remplir(e,neuf){const l=tablesDe(),t=l[imp.t]||l[0];if(!t)return;const slots=calcul(t).l.map(x=>({id:x.id,pct:Math.round(x.pct*100)/100}));
  if(neuf||!e.z)e.z={id:"",name:LIEU(t[1])};e.z.slots=slots;noterRep(e)}
// le niveau du Repousse va avec le lieu : l'overlay l'affiche
function noterRep(e){if(e.z){e.z.repel=imp.rep?Math.min(100,Math.max(0,Math.floor(+imp.lvl||0))):0;e.z.mod=1}}
function slotsPanel(e,draw,autres){return[lieu(e,draw),e.z?editeur(e,draw,autres(e.z.id)):null]}
function editeur(e,draw,autres){
  const z=e.z,tot=()=>z.slots.reduce((a,s)=>a+(+s.pct||0),0),Tt=h("span",{}),upd=()=>{const t=tot();Tt.textContent="Total"+(UI=="fr"?" : ":": ")+nb(t)+PC;Tt.className=!z.slots.length||Math.abs(t-100)<.06?"mut":"err"};upd();
  return h("div",{className:"con",id:"zed"},h("div",{className:"f"},h("label",{htmlFor:"zn"},"Nom affiché"),h("input",{id:"zn",value:z.name,maxLength:80,placeholder:"Nom du lieu",oninput:v=>{z.name=v.target.value;z.mod=1}})),
    z.slots.length?null:h("p",{className:"mut",style:"margin:0 0 8px"},"Ajoute les Pokémon de ce lieu, puis écris leurs taux."),
    z.slots.map((s,i)=>h("div",{className:"sl"},ic(s.id),h("span",{className:"nm"},raw(nomDe(s.id))),h("input",{id:"pc"+i,type:"number",min:0,max:100,step:"any",value:s.pct,"aria-label":"Pourcentage de "+nomDe(s.id),oninput:v=>{s.pct=v.target.value;z.mod=1;upd()}}),"%",
      h("button",{className:"link","aria-label":"Retirer "+nomDe(s.id),onclick:()=>{z.slots.splice(i,1);z.mod=1;draw()}},"✕"))),
    h("div",{className:"bar",style:"margin:8px 0 0"},h("button",{className:z.slots.length?"":"main",onclick:()=>ajouterPoke(e,draw)},"+ Pokémon"),z.slots.length>1?h("button",{onclick:()=>{z.slots.sort((a,b)=>b.pct-a.pct);z.mod=1;draw()}},"Trier"):null,h("span",{className:"sp"}),z.slots.length?Tt:null),
    autres.length?h("p",{className:"mut",style:"margin:8px 0 0;font-size:12px"},"Aussi utilisé par : "+autres.join(", ")):null,
    z.id?h("button",{className:"link danger",style:"margin:4px 0 0 -6px",onclick:async v=>{const b=v.currentTarget;if(!b.dataset.ok){b.dataset.ok=1;b.textContent=T("Confirmer la suppression");return}await api("/api/zone",{op:"delete",zone:{id:z.id}});e.zones=e.zones.filter(y=>y.id!=z.id);e.z=null;e.zone="";draw()}},"Supprimer ce lieu"):null)}
function lieu(e,draw){
  if(!R)return h("p",{className:"mut"},"Chargement…");
  const F=(l,i,...k)=>h("div",{className:"f"},h("label",{htmlFor:i},l),...k);
  const ls=imp.g==null?[]:[...new Set(R.tables.filter(t=>t[0].includes(imp.g)).map(t=>t[1]))].sort((a,b)=>LIEU(a).localeCompare(LIEU(b),UI,{numeric:true}));
  if(!ls.includes(imp.l))imp.l=null;const tl=tablesDe(),t=tl[imp.t]||tl[0],jeux=imp.g!=null;
  const lab=t=>[R.methodes[t[3]],t[2]].filter(Boolean).join(" · "),up=(k,v)=>{imp[k]=v;remplir(e);noterRep(e);draw()};
  const conds=t?[...new Set(t[4].flatMap(r=>(r[4]||[]).map(c=>c[0])))].sort():[],res=t&&calcul(t);
  const choisir=v=>{const k=v.startsWith("z:")&&e.zones.find(y=>y.id==v.slice(2));imp.t=0;imp.l=/^\d+$/.test(v)?+v:null;
    if(imp.l!=null)remplir(e,1);else if(v=="perso")e.z={id:"",name:"",slots:[],mod:1};else e.z=k?structuredClone(k):null;if(k||!e.z){imp.rep=!!k?.repel;imp.lvl=k?.repel||""}else noterRep(e);
    draw();if(v=="perso")document.getElementById("zn")?.focus()};
  return h("div",{},h("div",{className:"two"},
      F("Jeu","gj",h("select",{id:"gj",onchange:v=>{Object.assign(imp,{g:v.target.value===""?null:+v.target.value,l:null,t:0,cond:{}});try{localStorage.setItem("jeu",v.target.value)}catch{}draw()}},h("option",{value:""},"Choisir…"),[1,2,3,4,5,6,7,8].map(n=>h("optgroup",{label:GEN[n]},R.games.map((g,i)=>g[1]==n?h("option",{value:i,selected:i==imp.g},g[0]):null))))),
      F("Lieu","lj",h("select",{id:"lj",onchange:v=>choisir(v.target.value)},h("option",{value:""},"Aucun"),h("option",{value:"perso",selected:!t&&!!e.z&&!e.z.id},"✎ Custom"),
        e.zones.length?h("optgroup",{label:"Mes lieux"},e.zones.map(y=>h("option",{value:"z:"+y.id,selected:!t&&y.id==e.z?.id},raw(y.name)))):null,
        jeux?h("optgroup",{label:R.games[imp.g][0]},ls.map(l=>h("option",{value:l,selected:l===imp.l},raw(LIEU(l))))):null))),
    t&&F("Type de rencontre","tj",h("select",{id:"tj",onchange:v=>up("t",+v.target.value)},tl.map((y,i)=>h("option",{value:i,selected:y==t},lab(y))))),
    conds.length?h("div",{className:"two"},conds.map(k=>{const[n,v]=R.conditions[k],used=new Set([0,...t[4].flatMap(r=>(r[4]||[]).filter(c=>c[0]==k).flatMap(c=>c[1]))]);
      return F(n,"c"+k,h("select",{id:"c"+k,onchange:v=>{imp.cond[k]=+v.target.value;remplir(e);draw()}},v.map((x,i)=>used.has(i)?h("option",{value:i,selected:i==(imp.cond[k]||0)},x):null)))})):null,
    (t||e.z)&&h("div",{className:"two"},t&&talents()?F("Talent du 1er Pokémon","ab",h("select",{id:"ab",onchange:v=>up("ab",v.target.value)},[["","Aucun effet"],["statik","Statik"],["magnet","Magnépiège"],["regard","Regard Vif / Intimidation"]].map(([v,l])=>h("option",{value:v,selected:v==imp.ab},l)))):null,
      F(t?"Son niveau":"Niveau du 1er Pokémon","lv",h("input",{id:"lv",type:"number",min:1,max:100,value:imp.lvl,placeholder:"1 à 100",onchange:v=>up("lvl",v.target.value)}))),
    (t||e.z)&&h("label",{className:"chk f"},h("input",{type:"checkbox",checked:imp.rep,onchange:v=>up("rep",v.target.checked)}),"Repousse actif"),
    (t||e.z)&&imp.rep&&!+imp.lvl?h("p",{className:"err",style:"margin:0 0 8px"},"Indique le niveau du premier Pokémon pour le Repousse."):null,
    res&&!res.l.length?h("p",{className:"err",style:"margin:0 0 8px"},"Aucun Pokémon n'apparaît avec ces réglages."):null,
    res&&res.l.length&&res.garde<.999?h("p",{className:"mut",style:"margin:0 0 8px"},`Rythme conservé : ${nb(res.garde*100)}${PC} des rencontres habituelles.`):null,
    res&&res.base&&res.base!=100?h("p",{className:"err",style:"margin:0 0 8px"},"Cette combinaison n'est pas complète dans les données : vérifie les pourcentages."):null)}
