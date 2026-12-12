// Standalone supervised probes. Default path uses only local fixtures.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const prompt='Return exactly {"sum":5} for 2+3. Use no tools.';
const valid=x=>typeof x==='string' && /^[a-zA-Z0-9._/-]{1,120}$/.test(x);
const price=x=>Number.isFinite(x) && x>=0;
const ok=x=>/^\s*\{\s*"sum"\s*:\s*5\s*\}\s*$/.test(x);
const errorName=n=>({401:'AUTH_REQUIRED',402:'BILLING_BLOCKED',403:'DENIED',
  429:'RATE_LIMITED'}[n] ?? (n>=500?'OFFLINE':'REQUEST_FAILED'));

const report={test:'C',submitted:false};
function checkKey(k){
  assert(k.is_management_key===false && k.limit_reset===null);
  assert(price(k.limit) && k.limit===0.08);
  assert(price(k.limit_remaining) && k.limit_remaining>=0.08 && k.limit_remaining<=k.limit);
  assert(k.usage===0 && Date.parse(k.expires_at)>Date.now()+60000);
  if(k.effective_budget!=null){
    const r=k.effective_budget.remaining_usd;
    assert(price(r) && r>=0.08);
  } else assert(Array.isArray(k.budgets) && k.budgets.length===0);
}
async function router(secret,model,slug,display,http=fetch){
  assert(valid(slug) && display);
  async function call(path,body){
    if(http===fetch) report.stage=path;
    const r=await http('https://openrouter.ai/api/v1/'+path,{
      method:body?'POST':'GET',headers:{Authorization:'Bearer '+secret,'Content-Type':'application/json'},
      redirect:'error',signal:AbortSignal.timeout(15000),body:body && JSON.stringify(body)});
    if(!r.ok){
      const wait=r.headers.get('retry-after');
      Object.assign(report,{error:errorName(r.status),status:r.status,retrySeconds:/^\d+$/.test(wait)?Number(wait):null});
      throw Error();
    }
    const data=await r.json();
    assert(!data.error);
    return data;
  }
  const key=(await call('key')).data;
  if(http===fetch){
    report.stage='limit';
    report.checks={
      inferenceKey:key.is_management_key===false,
      limitUSD:price(key.limit)?key.limit:null,
      remainingUSD:price(key.limit_remaining)?key.limit_remaining:null,
      unused:key.usage===0,
      reset:key.limit_reset===undefined?'missing':key.limit_reset===null?'none':'enabled',
      expiry:key.expires_at==null?'missing':Date.parse(key.expires_at)>Date.now()+60000?'valid':'too soon',
      budgets:Array.isArray(key.budgets)?key.budgets.length:null,
      effective:key.effective_budget==null?'absent':price(key.effective_budget.remaining_usd)&&key.effective_budget.remaining_usd>=0.08?'valid':'unclear or insufficient'
    };
  }
  checkKey(key);
  const m=(await call('models')).data.find(x=>x.id===model);
  assert(m?.supported_parameters.includes('max_completion_tokens'));
  for(const [field,cap] of [['prompt',1e-6],['completion',2e-6]]){
    const v=m.pricing[field];
    assert(typeof v==='string' && v.trim() && price(+v) && +v<=cap);
  }
  assert(+(m.pricing.request??0)===0 && !Object.keys(m.pricing.overrides??{}).length);
  if(http===fetch){
    const choices=(await call('endpoints/zdr')).data.filter(x=>x.model_id===model && x.tag===slug);
    assert.equal(choices.length,1);
    const x=choices[0];
    assert(x.provider_name===display && x.safety_retention===false && x.status===0);
    assert(x.supported_parameters.includes('max_completion_tokens'));
    assert(+x.pricing.prompt===1e-7 && +x.pricing.completion===4e-7);
    report.submitted=true;
  }
  const start=performance.now();
  const r=await call('chat/completions',{model,messages:[{role:'user',content:prompt}],
    max_completion_tokens:32,stream:false,provider:{only:[slug],allow_fallbacks:false,require_parameters:true,
      data_collection:'deny',zdr:true,max_price:{prompt:1,completion:2,request:0}}});
  const u=r.usage;
  if(http===fetch){
    report.inferenceMs=Math.round(performance.now()-start);
    if(price(u?.cost)) report.cost=u.cost;
    if(price(u?.prompt_tokens)) report.input=u.prompt_tokens;
    if(price(u?.completion_tokens)) report.output=u.completion_tokens;
  }
  assert(r.model===model && r.provider===display && price(u.cost) && u.cost<=0.08);
  assert(price(u.prompt_tokens) && u.prompt_tokens<=4096 && price(u.completion_tokens) && u.completion_tokens<=32);
  assert(r.choices.length===1 && r.choices[0].finish_reason==='stop');
  assert(!r.choices[0].message.tool_calls && ok(r.choices[0].message.content));
  if(http===fetch) Object.assign(report,{model,provider:display,sum:5});
  const updated=(await call('key')).data;
  assert(price(updated.usage));
  const delta=updated.usage-key.usage;
  if(http===fetch) report.delta=delta;
  assert(price(delta) && Math.abs(delta-u.cost)<1e-8);
}

function policy(model,controller){
  let count=0;
  function deny(){controller.abort(); throw Error()}
  return {tools:[],allowedTools:[],permissionMode:'dontAsk',canUseTool:deny,settingSources:[],
    plugins:[],extensions:[],agents:{},hooks:{},skills:[],mcpServers:{},strictMcpConfig:true,
    allowedMcpServerNames:[],persistSession:false,enableFileCheckpointing:false,memory:{},
    promptSuggestions:false,asyncUserInteraction:false,maxTurns:1,abortController:controller,
    extraArgs:{'max-model-request-retries':'0','max-output-tokens':'32'},
    resolveModel(ctx){
      if(!model || ++count!==1 || ctx.purpose!=='main' || ctx.agentId ||
        !ctx.availableModels.some(x=>x.value===model && x.isEnabled===true && x.source==='system')) deny();
      return {model};
    }};
}
function snapshot(s){
  assert(s);
  function bucket(b){return Object.fromEntries(['total','used','remaining','percentage'].map(
    k=>[k,price(b?.[k])?b[k]:null]));}
  return {plan:bucket(s.userQuota),addon:bucket(s.addOnQuota),
    exceeded:typeof s.isQuotaExceeded==='boolean'?s.isQuotaExceeded:null};
}
// Reproduce daemon validation without sending a prompt or reading credentials.
async function offlineInit(){
  const sdk=await import('@qoder-ai/qoder-agent-sdk');
  const ctrl=new AbortController();
  const hard=setTimeout(()=>process.exit(3),20000);
  try{
    const daemon=await sdk.startDaemon({launchMode:'process',pathToQoderCLIExecutable:'/opt/qodercli',stderr:()=>{}});
    assert.equal((await daemon.listSessions()).length,0);
    async function* empty(){}
    const q=sdk.query({prompt:empty(),options:{daemon,...policy(null,ctrl),cwd:'/tmp'}});
    await q.initializationResult();
    console.log('Initialization succeeded, recheck effective permissions');
  }finally{
    ctrl.abort();
    await sdk.shutdownDaemon();
    clearTimeout(hard);
  }
}

async function selftest(){
  const key={limit:0.08,limit_remaining:0.08,usage:0,is_management_key:false,limit_reset:null,
    expires_at:new Date(Date.now()+3600000).toISOString(),budgets:[]};
  checkKey(key);
  for(const patch of [{limit:null},{limit_remaining:null},{limit_reset:'daily'},{is_management_key:true},
    {effective_budget:{remaining_usd:0.01}},{budgets:undefined},{expires_at:null}])
    assert.throws(()=>checkKey({...key,...patch}));
  const ctx={purpose:'main',availableModels:[{value:'sample',source:'system',isEnabled:true}]};
  for(let i=0;i<100;i++){
    const c=new AbortController(), p=policy('sample',c);
    assert.deepEqual(p.tools,[]);
    assert.equal(p.resolveModel(ctx).model,'sample');
    assert.throws(()=>p.resolveModel(ctx));
    assert(c.signal.aborted);
    assert.throws(()=>policy('sample',new AbortController()).resolveModel({...ctx,purpose:'task'}));
  }
  assert.equal(snapshot({}).plan.remaining,null);
  assert.deepEqual([401,402,403,429,503].map(errorName),['AUTH_REQUIRED','BILLING_BLOCKED','DENIED','RATE_LIMITED','OFFLINE']);
  let posts=0;
  await router('synthetic','test/one','one','One',async (url,options)=>{
    if(url.endsWith('/key')) return Response.json({data:{...key,usage:posts*0.001}});
    if(url.endsWith('/models')) return Response.json({data:[{id:'test/one',supported_parameters:['max_completion_tokens'],
      pricing:{prompt:'0.000001',completion:'0.000002'}}]});
    posts++;
    const b=JSON.parse(options.body);
    assert.equal(b.max_completion_tokens,32);
    assert.deepEqual(b.provider.only,['one']);
    assert.equal(b.provider.zdr,true);
    assert.equal(b.provider.allow_fallbacks,false);
    assert.equal(b.provider.data_collection,'deny');
    return Response.json({model:b.model,provider:'One',usage:{cost:0.001,prompt_tokens:22,completion_tokens:6},
      choices:[{finish_reason:'stop',message:{content:'{"sum":5}'}}]});
  });
  assert.equal(posts,1);
  for(const patch of [{limit:null},{limit_remaining:0},{is_management_key:true}]){
    let calls=0;
    await assert.rejects(router('fixture','test/one','one','One',async()=>{
      calls++;
      return Response.json({data:{...key,...patch}});
    }));
    assert.equal(calls,1);
  }
  let attempted=0;
  await assert.rejects(router('fixture','test/one','one','One',async(url)=>{
    if(url.endsWith('/key')) return Response.json({data:key});
    if(url.endsWith('/models')) return Response.json({data:[{id:'test/one',supported_parameters:['max_completion_tokens'],
      pricing:{prompt:'0.000001',completion:'0.000002'}}]});
    attempted++;
    throw new DOMException('simulated','TimeoutError');
  }),{name:'TimeoutError'});
  assert.equal(attempted,1);
  console.log(process.platform,process.arch,process.version,'offline OK');
}

const [mode,gate,model,slug,display]=process.argv.slice(2);
if(mode==='offline-init'){
  assert(process.platform==='linux' && process.getuid()===10001);
  const {networkInterfaces}=await import('node:os');
  assert.deepEqual(Object.keys(networkInterfaces()),['lo']);
  try{await offlineInit()}catch(e){console.error('offline-init:',String(e.message).slice(0,200));process.exitCode=2}
}
else if(!mode || mode==='selftest') await selftest();
else{
  try{
    assert(mode==='router' && gate==='--approved-isolated-budget-verified');
    assert(process.platform==='linux' && process.arch==='x64' && process.getuid()!==0);
    assert(model==='openai/gpt-4.1-nano' && slug==='azure' && display==='Azure');
    assert(!process.stdin.isTTY && process.argv.length===7);
    const secret=readFileSync(0,'utf8').trim();
    assert(secret && !/\s/.test(secret));
    await router(secret,model,slug,display);
    console.log(JSON.stringify({...report,ok:true}));
  }catch{
    console.log(JSON.stringify({...report,ok:false}));
    process.exitCode=2;
  }
}
