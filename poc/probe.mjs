// Standalone supervised probes. Default path uses only local fixtures.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const prompt='Return exactly {"sum":5} for 2+3. Use no tools.';
const valid=x=>typeof x==='string' && /^[a-zA-Z0-9._/-]{1,120}$/.test(x);
const price=x=>Number.isFinite(x) && x>=0;
const ok=x=>/^\s*\{\s*"sum"\s*:\s*5\s*\}\s*$/.test(x);
const errorName=n=>({401:'AUTH_REQUIRED',402:'BILLING_BLOCKED',403:'DENIED',
  429:'RATE_LIMITED'}[n] ?? (n>=500?'OFFLINE':'REQUEST_FAILED'));

function checkKey(k){
  assert(k.is_management_key===false && k.limit_reset===null);
  assert(price(k.limit) && k.limit<=0.25 && k.limit>=0.08);
  assert(price(k.limit_remaining) && k.limit_remaining>=0.08 && k.limit_remaining<=k.limit);
  assert(price(k.usage) && k.usage<=0.17 && Date.parse(k.expires_at)>Date.now()+60000);
  if(k.effective_budget!=null){
    const r=k.effective_budget.remaining_usd;
    assert(price(r) && r>=0.08);
  } else assert(Array.isArray(k.budgets) && k.budgets.length===0);
}
async function router(secret,model,slug,display,http=fetch){
  assert(valid(slug) && display);
  async function call(path,body){
    const r=await http('https://openrouter.ai/api/v1/'+path,{
      method:body?'POST':'GET',headers:{Authorization:'Bearer '+secret,'Content-Type':'application/json'},
      redirect:'error',signal:AbortSignal.timeout(15000),body:body && JSON.stringify(body)});
    if(!r.ok){
      const wait=r.headers.get('retry-after');
      console.log(errorName(r.status),'retry seconds',/^\d+$/.test(wait)?Number(wait):null);
      throw Error();
    }
    const data=await r.json();
    assert(!data.error);
    return data;
  }
  const key=(await call('key')).data;
  checkKey(key);
  const m=(await call('models')).data.find(x=>x.id===model);
  assert(m?.supported_parameters.includes('max_tokens'));
  for(const [field,cap] of [['prompt',1e-6],['completion',2e-6]]){
    const v=m.pricing[field];
    assert(typeof v==='string' && v.trim() && price(+v) && +v<=cap);
  }
  assert(+(m.pricing.request??0)===0 && !Object.keys(m.pricing.overrides??{}).length);
  const r=await call('chat/completions',{model,messages:[{role:'user',content:prompt}],
    max_tokens:32,stream:false,provider:{only:[slug],allow_fallbacks:false,require_parameters:true,
      data_collection:'deny',zdr:true,max_price:{prompt:1,completion:2,request:0}}});
  const u=r.usage;
  assert(r.model===model && r.provider===display && price(u.cost) && u.cost<=0.08);
  assert(price(u.prompt_tokens) && u.prompt_tokens<=4096 && price(u.completion_tokens) && u.completion_tokens<=32);
  assert(r.choices.length===1 && r.choices[0].finish_reason==='stop');
  assert(!r.choices[0].message.tool_calls && ok(r.choices[0].message.content));
  const delta=(await call('key')).data.usage-key.usage;
  if(http===fetch) console.log({model,provider:display,input:u.prompt_tokens,output:u.completion_tokens,cost:u.cost,delta});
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
async function qoder(secret,model){
  const sdk=await import('@qoder-ai/qoder-agent-sdk');
  const ctrl=new AbortController();
  const timer=setTimeout(()=>ctrl.abort(),20000);
  const hard=setTimeout(()=>process.exit(3),25000);
  let release;
  const permit=new Promise(r=>{release=r});
  async function* input(){
    if(await permit) yield {type:'user',message:{role:'user',content:prompt},parent_tool_use_id:null};
  }
  try{
    const daemon=await sdk.startDaemon({launchMode:'process',auth:sdk.accessToken(secret),
      pathToQoderCLIExecutable:'/opt/qodercli',stderr:()=>{},env:{HOME:'/tmp',PATH:'/usr/bin:/bin'}});
    const q=sdk.query({prompt:input(),options:{daemon,...policy(model,ctrl),cwd:'/tmp'}});
    const init=await q.initializationResult();
    assert(init.permissionMode==='dontAsk' && init.asyncUserInteraction===false);
    assert(init.agents.length===0 && init.skills?.length===0 && init.commands.length===0);
    assert.equal((await q.mcpServerStatus()).length,0);
    const before=snapshot(await q.getUsageInfo());
    const models=await q.getAvailableModels({fetchStrategy:'live'});
    const eligible=models.filter(x=>valid(x.value) && x.isEnabled===true && x.source==='system');
    console.log({before,eligible:eligible.map(x=>x.value),excluded:models.length-eligible.length});
    if(!model){
      console.log({afterDiscovery:snapshot(await q.getUsageInfo())});
      return;
    }
    assert(before.addon.remaining===0);
    assert(before.exceeded===false && before.plan.remaining>=6 && eligible.some(x=>x.value===model));
    release(true);
    let clean=false,replies=0;
    for await(const e of q){
      if(e.type==='system' && e.subtype==='init'){
        assert(e.tools.length===0 && e.mcp_servers.length===0 && !e.agents?.length);
        clean=true;
      }else if(e.type==='assistant'){
        assert(clean && ++replies===1 && e.message.model===model);
        assert(e.message.content.every(b=>b.type==='text'));
        const c=e.message.usage?.credits;
        console.log({requestCredits:price(c)?c:null});
      }else if(e.type==='result'){
        assert(clean && replies===1 && e.subtype==='success' && !e.is_error && ok(e.result));
        assert.deepEqual(Object.keys(e.modelUsage),[model]);
        assert(price(e.total_credits) && e.total_credits>0 && e.total_credits<=6);
        assert(e.num_turns===1 && e.modelUsage[model].outputTokens<=32);
        console.log({model,sessionCredits:e.total_credits,after:snapshot(await daemon.getUsageInfo())});
        return;
      }else throw Error();
    }
    throw Error();
  }finally{
    release(false);
    ctrl.abort();
    clearTimeout(timer);
    await sdk.shutdownDaemon();
    clearTimeout(hard);
  }
}

async function selftest(){
  const key={limit:0.25,limit_remaining:0.25,usage:0,is_management_key:false,limit_reset:null,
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
    if(url.endsWith('/models')) return Response.json({data:[{id:'test/one',supported_parameters:['max_tokens'],
      pricing:{prompt:'0.000001',completion:'0.000002'}}]});
    posts++;
    const b=JSON.parse(options.body);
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
    if(url.endsWith('/models')) return Response.json({data:[{id:'test/one',supported_parameters:['max_tokens'],
      pricing:{prompt:'0.000001',completion:'0.000002'}}]});
    attempted++;
    throw new DOMException('simulated','TimeoutError');
  }),{name:'TimeoutError'});
  assert.equal(attempted,1);
  console.log(process.platform,process.arch,process.version,'offline OK');
}

const [mode,gate,model,slug,display]=process.argv.slice(2);
if(!mode || mode==='selftest') await selftest();
else{
  try{
    assert(['catalog','qoder','router'].includes(mode) && gate==='--approved-isolated-budget-verified');
    assert(process.platform==='linux' && process.arch==='x64' && process.getuid()!==0);
    assert(mode==='catalog'?!model:valid(model) && !model.includes('auto'));
    assert(!process.stdin.isTTY && process.argv.length===(mode==='catalog'?4:mode==='qoder'?5:7));
    const secret=readFileSync(0,'utf8').trim();
    assert(secret && !/\s/.test(secret));
    if(mode==='router') await router(secret,model,slug,display);
    else await qoder(secret,model);
  }catch{
    console.error('STOP: precondition, failed request or unresolved usage. Do not retry.');
    process.exitCode=2;
  }
}
