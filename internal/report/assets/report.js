"use strict";
const main = document.querySelector("main");
const client = "Gonkey", service = "Service under test";
function el(parent, tag, text, cls) {
  const node = document.createElement(tag);
  if (text != null) node.textContent = text;
  if (cls) node.className = cls;
  parent.append(node);
  return node;
}
function link(parent, label, href, cls) {
  const a = el(parent,"a",label,cls);
  a.href = href;
  return a;
}
function filter(key,value) {
  return "#" + new URLSearchParams({[key]:value});
}
function button(parent,label,action) {
  const b = el(parent,"button",label);
  b.onclick = action;
  return b;
}
function svg(parent,tag,attrs,text) {
  const node = document.createElementNS("http://www.w3.org/2000/svg",tag);
  for (const [k,v] of Object.entries(attrs)) node.setAttribute(k,v);
  if (text != null) node.textContent = text;
  parent.append(node);
  return node;
}
function diagram(title,width,height) {
  const bar = el(main,"div",null,"bar");
  el(bar,"h2",title);
  const frame = el(main,"div",null,"frame");
  frame.tabIndex = 0;
  frame.setAttribute("aria-label",title);
  const graph = svg(frame,"svg",{viewBox:[0,0,width,height].join(" "),width,height});
  let scale = 1;
  function resize(factor) {
    scale = Math.min(3,Math.max(.2,factor));
    graph.setAttribute("width",width*scale);
    graph.setAttribute("height",height*scale);
  }
  button(bar,"−",()=>resize(scale/1.2)).ariaLabel="Zoom out";
  button(bar,"+",()=>resize(scale*1.2)).ariaLabel="Zoom in";
  button(bar,"Fit",()=>resize(frame.clientWidth/width));
  button(bar,"100%",()=>resize(1));
  graph.onpointerdown = e=>{
    if (e.pointerType!=="mouse" || e.target.closest("a")) return;
    graph.setPointerCapture(e.pointerId);
    graph.onpointermove = p=>frame.scrollBy(-p.movementX,-p.movementY);
  };
  graph.onlostpointercapture = ()=>graph.onpointermove=null;
  return graph;
}
function label(g,x,y,text,max,href) {
  const parent = href ? svg(g,"a",{href}) : g;
  const node = svg(parent,"text",{x,y},text.length>max?text.slice(0,max-1)+"…":text);
  svg(node,"title",{},text);
}
function arrow(g,x,end,y) {
  const dir = end>x?1:-1;
  svg(g,"path",{d:`M${x} ${y} H${end} m${-8*dir} -5 l${8*dir} 5 l${-8*dir} 5`});
}
function overview(data) {
  el(main,"small",data.Root+"   /   "+data.Version+"   /   "+new Date(data.Started).toLocaleString());
  el(main,"h1","Gonkey report");
  if(data.Partial) el(main,"p","Incomplete run · some results unavailable","broken");
  const stats=el(main,"section",null,"stats");
  const deps=Object.keys(data.Nodes).filter(x=>x!==client&&x!==service);
  for(const key of ["passed","failed","broken","skipped","unavailable"]) {
    link(stats,(data.Counts[key]||0)+" "+key,filter("Status",key),key);
  }
  el(stats,"span",data.Duration);
  el(main,"p",`${data.Suites.length} suites · ${data.Files.length} files · ${data.Tests} tests · ${data.Cases.length} cases · ${deps.length} dependencies`);
  const nodes = Object.keys(data.Nodes).sort((a,b)=>data.Nodes[b].Cases-data.Nodes[a].Cases);
  const rank = name => name===client?0:name===service?1:name.startsWith("Mock · ")?2:3;
  nodes.sort((a,b)=>rank(a)-rank(b));
  if(nodes.length) {
    const g=diagram("Dependency map",1090,60+nodes.length*44);
    ["Source","Participant / type","Tests","Cases","Seen¹","Events","Pass","Fail"].forEach((t,i)=>
      label(g,[20,268,640,710,780,850,930,1000][i],30,t,30));
    nodes.forEach((name,i)=>{
      const n=data.Nodes[name],y=66+i*44;
      const mock=name.startsWith("Mock · ");
      const src=name===client?"Test runner":mock?service:client;
      const href=name===client||name===service?"#catalog":filter("Dependency",name);
      const group=svg(g,"g",{"stroke-dasharray":n.Observed?"":"4 4"});
      svg(group,"rect",{x:252,y:y-23,width:370,height:34,rx:6});
      label(g,20,y,src,21);
      if(name!==client) arrow(group,180,240,y-5);
      label(g,268,y,name,40,href);
      [n.Tests,n.Cases,n.Observed,n.Calls,n.Passed,n.Failed].forEach((v,j)=>
        label(g,[640,710,780,850,930,1000][j],y,String(v),9));
    });
    el(main,"small","¹ Cases with observed activity. Arrows show initiators. Events include replies. Pass / Fail count recorded outcomes.");
  }
  el(main,"h2","Case catalog").id="catalog";
  const controls=el(main,"section",null,"bar");
  const input=el(controls,"input");
  input.type="search";
  input.placeholder="Search cases, routes, dependencies…";
  input.ariaLabel="Search";
  const fields={};
  for (const [key,values] of Object.entries({
    Suite:data.Suites,File:data.Files,Status:Object.keys(data.Counts),Dependency:deps,
    Method:data.Cases.map(c=>c.Method)
  })) {
    const select=fields[key]=el(controls,"select");
    select.ariaLabel=key;
    select.add(new Option(key,""));
    for (const value of [...new Set(values)].sort()) select.add(new Option(value,value));
  }
  button(controls,"Clear",()=>{location.hash="";restore()});
  const paging=el(main,"div",null,"bar"), list=el(main,"section");
  let page=0, matches=[];
  function draw() {
    paging.replaceChildren();
    list.replaceChildren();
    const start=page*50;
    button(paging,"Previous",()=>{page--;draw()}).disabled=!page;
    el(paging,"span",matches.length?`${start+1}–${Math.min(start+50,matches.length)} of ${matches.length}`:"No matching cases");
    button(paging,"Next",()=>{page++;draw()}).disabled=start+50>=matches.length;
    let last={};
    for (const c of matches.slice(start,start+50)) {
      if(c.Suite!==last.Suite) link(list,c.Suite,filter("Suite",c.Suite),"suite");
      if(c.File!==last.File) link(list,c.File,filter("File",c.File),"file");
      if(c.File!==last.File||c.Test!==last.Test) el(list,"h3",c.Test);
      const row=link(list,"","tests/"+c.ID+".html","row");
      el(row,"strong",c.Status,c.Status);
      el(row,"span",c.Name);
      el(row,"code",c.Method+" "+c.Path);
      el(row,"small",(c.Dependencies||[]).join(", "));
      el(row,"small",c.Duration);
      last=c;
    }
  }
  function search() {
    const q=input.value.toLowerCase();
    const active=Object.entries(fields).filter(([,f])=>f.value);
    matches=data.Cases.filter(c=>
      active.every(([key,f])=>key==="Dependency"?(c.Dependencies||[]).includes(f.value):c[key]===f.value)
      &&(!q||Object.values(c).join(" ").toLowerCase().includes(q)));
    page=0;
    draw();
  }
  function restore() {
    const params=new URLSearchParams(location.hash.slice(1));
    for (const [key,f] of Object.entries(fields)) f.value=params.get(key)||"";
    input.value=params.get("q")||"";
    search();
    if(location.hash) controls.scrollIntoView();
  }
  controls.oninput=()=>{
    const params=new URLSearchParams();
    if(input.value) params.set("q",input.value);
    for(const [key,f] of Object.entries(fields)) if(f.value) params.set(key,f.value);
    history.replaceState(null,"","#"+params);
    search();
  };
  window.onhashchange=restore;
  restore();
}
function detail(c) {
  document.title=c.Name+" · "+c.Test;
  const nav=el(main,"nav",null,"bar");
  const home="../index.html";
  link(nav,"Report",home);
  for(const k of ["Suite","File","Test"]) {
    el(nav,"span","›");
    link(nav,c[k],home+filter(k==="Test"?"q":k,c[k]));
  }
  el(nav,"span","› "+c.Name);
  el(main,"h1",c.Name);
  const bar=el(main,"section",null,"bar");
  el(bar,"strong",c.Status,c.Status);
  el(bar,"span",c.Duration);
  el(bar,"code",c.Method+" "+c.Path);
  if(c.Previous) link(bar,"← Previous",c.Previous+".html");
  if(c.Next) link(bar,"Next →",c.Next+".html");
  for(const message of c.Errors||[]) el(main,"p",message,"failed");
  const all=c.Events||[], events=all.filter(e=>!e.Unordered);
  const seen=new Set(all.flatMap(e=>[e.From,e.To]));
  const names=[client,service,...(c.Dependencies||[])];
  const tags=el(main,"section",null,"bar");
  for(const name of names) {
    const declared=(c.Declared||[]).includes(name);
    const state=seen.has(name)?(!declared&&name!==client&&name!==service?"observed, undeclared":"observed"):c.Status==="broken"||c.Status==="unavailable"?"unavailable":"not observed";
    const text=name+" · "+(declared?"declared, ":"")+state;
    if(name===client||name===service) el(tags,"small",text);
    else link(tags,text,home+filter("Dependency",name));
  }
  if(!all.length) el(main,"p","No interaction data available.");
  if(events.length) {
    const x=new Map(names.map((name,i)=>[name,460+i*220]));
    const g=diagram("Sequence",580+(names.length-1)*220,68+events.length*42);
    for(const [name,pos] of x) {
      label(g,pos-90,26,name,22,name===client||name===service?null:home+filter("Dependency",name));
      svg(g,"line",{x1:pos,x2:pos,y1:40,y2:58+events.length*42});
    }
    events.forEach((e,i)=>{
      const y=66+i*42,a=x.get(e.From),b=x.get(e.To);
      label(g,16,y+4,(i+1)+"  "+e.Label+(e.Status?" · "+e.Status:""),49,"#event"+i);
      if(a===b){
        svg(g,"path",{d:`M${a} ${y-10} h42 v20`});
        arrow(g,a+42,a,y+10);
      } else arrow(g,a,b,y);
    });
  }
  function rows(items,title,ordered) {
    if(!items.length)return;
    el(main,"h2",title);
    items.forEach((e,i)=>{
      const row=el(main,"article");
      if(ordered) row.id="event"+i;
      el(row,"small",(ordered?(i+1)+" · ":"")+e.At+"   "+e.From+" → "+e.To);
      el(row,"div",e.Label+"  "+(e.Status||"")+(e.Duration?" · "+(e.Duration/1e6).toFixed(2)+" ms":""),e.Status);
      if(e.Detail){
        const panel=el(row,"details");
        el(panel,"summary","JSON preview");
        el(panel,"pre",e.Detail);
      }
    });
  }
  rows(events,"Interactions and checks",true);
  rows(all.filter(e=>e.Unordered),"Order unknown",false);
}
const data=document.querySelector("#detail");
if(data) detail(JSON.parse(data.textContent));
else overview(catalog);
