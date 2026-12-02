// End-to-end test of the generated dashboard pages (list / create / edit / show) in a simulated
// browser with Alpine and a mock API. Assumes the example m.yaml `Post` model.
// Run: see .github/workflows/ci.yml (job "dashboard-e2e") or tests/dashboard_e2e/README.md
const {JSDOM,VirtualConsole}=require("jsdom");const fs=require("fs");
const alpine=fs.readFileSync(require.resolve("alpinejs/dist/cdn.min.js"),"utf8");
const crud=fs.readFileSync(process.env.CRUD_JS,"utf8");
const sleep=ms=>new Promise(r=>setTimeout(r,ms));let fails=0;
const ok=(c,m)=>{console.log((c?"PASS ":"FAIL ")+m);if(!c)fails++};
async function open(page,url,api){
  let html=fs.readFileSync(`${process.env.PAGES}/${page}.html`,"utf8").replace(/<script[^>]*src="[^"]*"[^>]*><\/script>/g,"");
  const calls=[];const vc=new VirtualConsole();const errs=[];vc.on("jsdomError",e=>{if(!/navigation/i.test(e.message))errs.push(e.message)});
  const dom=new JSDOM(html,{runScripts:"dangerously",url,pretendToBeVisual:true,virtualConsole:vc,beforeParse(w){
    w.confirm=()=>true;
    w.fetch=async(u,o={})=>{calls.push({u,method:o.method||"GET",h:o.headers||{},body:o.body?JSON.parse(o.body):undefined});return api(u,o)};}});
  const w=dom.window;
  for(const src of [crud,alpine]){const s=w.document.createElement("script");s.textContent=src;w.document.body.appendChild(s)}
  await sleep(300);return{w,d:w.document,calls,errs}}
const res=(status,body)=>({ok:status<400,status,redirected:false,headers:{get:()=>"application/json"},json:async()=>body});
const posts=[{id:1,title:"Hello",slug:"hello",content:"x",featured:true,published_at:"2026-01-02T03:04:05Z"},{id:2,title:"World",slug:"world",content:"y",featured:false}];
(async()=>{
 // ---------- LIST ----------
 let {w,d,calls,errs}=await open("list","http://localhost/dashboard/posts",(u,o)=>{
   if((o.method||"GET")==="DELETE")return res(200,{});return res(200,{data:posts,has_more:true,page:1,page_size:20})});
 const rows=()=>d.querySelectorAll("tbody tr").length;
 ok(calls[0]&&calls[0].u.startsWith("/_data/dashboard/posts?page=1&page_size=20"),"list loads from the API: "+(calls[0]&&calls[0].u));
 ok(calls[0].h["X-CSRFToken"]==="csrf-123"&&!calls[0].h.Authorization,"uses the session (CSRF header, no bearer token)");
 const tds=[...d.querySelectorAll("tbody td")].map(x=>x.textContent.trim());
 ok(tds.includes("Hello")&&tds.includes("World"),"rows rendered with real titles");
 ok(d.querySelector('a[href="/dashboard/posts/1/get"]')&&d.querySelector('a[href="/dashboard/posts/2/edit"]'),"row actions link to the right show/edit routes");
 ok(!!d.querySelector('a[href="/dashboard/posts/new-post"]'),"New button present (permitted)");
 ok([...d.querySelectorAll("th")].some(t=>t.textContent.includes("Title")),"column headers generated from fields");
 const search=d.querySelector('input[type=search]');search.value="abc";search.dispatchEvent(new w.Event("input"));await sleep(700);
 ok(calls.some(c=>c.u.includes("search=abc")&&c.u.includes("page=1")),"debounced search calls API with search=abc");
 [...d.querySelectorAll("th")].find(t=>t.textContent.includes("Title")).click();await sleep(200);
 ok(calls.some(c=>c.u.includes("sort_by=title")&&c.u.includes("sort_dir=asc")),"clicking a header sorts via API");
 const before=calls.length;[...d.querySelectorAll("button")].find(b=>b.textContent.trim()==="Delete").click();await sleep(300);
 ok(calls.slice(before).some(c=>c.method==="DELETE"&&c.u==="/_data/dashboard/posts/1")&&calls.slice(before).some(c=>c.method==="GET"),"Delete → DELETE /_data/dashboard/posts/1 then list reloads");
 ok(errs.length===0,"no page errors"+(errs.length?": "+errs[0]:""));
 // ---------- 401 ----------
 ({w,d,calls}=await open("list","http://localhost/dashboard/posts",()=>res(401,{error:"unauthorized"})));
 ok(/expired|sign in/i.test(d.body.textContent),"401 shows a clear message instead of an empty table");
 // ---------- SESSION EXPIRED (redirect to login) ----------
 ({w,d,calls}=await open("list","http://localhost/dashboard/posts",()=>({ok:true,status:200,redirected:true,url:"http://localhost/user/auth/login",headers:{get:()=>"text/html"},json:async()=>{throw new Error("html")}})));
 ok(/session has expired/i.test(d.body.textContent),"redirect to login is reported as an expired session, not an empty table");
 // ---------- CREATE ----------
 ({w,d,calls,errs}=await open("create","http://localhost/dashboard/posts/new-post",(u,o)=>res(201,{data:{id:9}})));
 const setv=(sel,v)=>{const e=d.querySelector(sel);if(e.type==="checkbox"){e.checked=v}else e.value=v;e.dispatchEvent(new w.Event((e.type==="checkbox"||e.tagName==="SELECT")?"change":"input"))};
 const save=()=>[...d.querySelectorAll("button")].find(b=>b.textContent.trim()==="Save").click();
 save();await sleep(200);
 ok(!calls.some(c=>c.method==="POST")&&/Required/.test(d.body.textContent),"required fields block submit and show 'Required'");
 setv("[x-model=\"values['title']\"]","My post");setv("[x-model=\"values['slug']\"]","my-post");setv("textarea[x-model=\"values['content']\"]","Body");
 setv("[x-model=\"values['author_id']\"]","u1");setv("[x-model=\"values['category_id']\"]","7");setv("select[x-model=\"values['status']\"]","published");setv("[x-model=\"values['featured']\"]",true);
 save();await sleep(300);
 const post=calls.find(c=>c.method==="POST");
 ok(!!post&&post.u==="/_data/dashboard/posts","valid form POSTs to /_data/dashboard/posts");
 ok(post&&post.body.title==="My post"&&post.body.category_id===7&&post.body.featured===true&&post.body.status==="published"&&!("excerpt" in post.body),"payload typed correctly (number, boolean, enum), empty optionals omitted: "+JSON.stringify(post&&post.body));
 // ---------- EDIT ----------
 ({w,d,calls}=await open("edit","http://localhost/dashboard/posts/5/edit",(u,o)=>(o.method||"GET")==="GET"?res(200,{data:{id:5,title:"Old",slug:"old",content:"c",author_id:"u1",featured:true,status:"draft",tags:["a","b"]}}):res(200,{})));
 await sleep(200);
 ok(calls[0]&&calls[0].u==="/_data/dashboard/posts/5","edit page loads the record from /_data/dashboard/posts/5");
 ok(d.querySelector("[x-model=\"values['title']\"]").value==="Old"&&d.querySelector("select[x-model=\"values['status']\"]").value==="draft"&&d.querySelector("[x-model=\"values['featured']\"]").checked,"form is pre-filled (text, select, checkbox)");
 setv("[x-model=\"values['title']\"]","New");save();await sleep(300);
 const patch=calls.find(c=>c.method==="PATCH");ok(!!patch&&patch.u==="/_data/dashboard/posts/5"&&patch.body.title==="New","Save → PATCH /_data/dashboard/posts/5 with the edit");
 // ---------- SHOW ----------
 ({w,d,calls}=await open("show","http://localhost/dashboard/posts/5/get",()=>res(200,{data:{id:5,title:"Detail",slug:"d"}})));
 await sleep(200);
 ok(/Detail/.test(d.body.textContent)&&calls[0].u==="/_data/dashboard/posts/5","show page displays the record");
 console.log(fails?"\nFAILED "+fails:"\nALL CRUD PAGE CHECKS PASSED");process.exit(fails?1:0)})();
