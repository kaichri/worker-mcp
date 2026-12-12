// Supervised experiment only. Never pass a token on argv.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {networkInterfaces} from 'node:os';
import {readFileSync,readdirSync} from 'node:fs';
import {accessToken,startDaemon,shutdownDaemon} from '@qoder-ai/qoder-agent-sdk';

const [mode,gate,id]=process.argv.slice(2);
const offline=mode==='offline';
const both=gate==='--approved-once-both-included-pools';
const bin='/opt/qodercli';
const number=x=>Number.isFinite(x) && x>=0;
const valid=x=>typeof x==='string' && /^[a-zA-Z0-9._/-]{1,100}$/.test(x);
function bucket(b){
  return {used:number(b?.used)?b.used:null,remaining:number(b?.remaining)?b.remaining:null,
    unit:valid(b?.unit)?b.unit:null};
}
async function usage(d){
  const u=await d.getUsageInfo();
  return {plan:bucket(u?.userQuota),addon:bucket(u?.addOnQuota),exceeded:u?.isQuotaExceeded??null};
}
function once(secret,model){
  const args=['--model',model,...(model==='qfmodel'?['--thinking','disabled']:[]),'--permission-mode','dont_ask','--tools','',
    '--strict-mcp-config','--mcp-config','{"mcpServers":{}}','--setting-sources','',
    '--no-session-persistence','--max-model-request-retries','0','--max-output-tokens','32',
    '--max-turns','1','--output-format','json','-p','Return exactly {"sum":5} for 2+3. Use no tools.'];
  return new Promise((resolve,reject)=>{
    const child=spawn(bin,args,{cwd:'/tmp',stdio:['ignore','pipe','pipe'],
      env:{PATH:'/usr/bin:/bin',HOME:'/tmp',XDG_CONFIG_HOME:'/tmp/config',
        XDG_CACHE_HOME:'/tmp/cache',XDG_STATE_HOME:'/tmp/state',
        ...(offline?{}:{QODER_PERSONAL_ACCESS_TOKEN:secret})}});
    const timer=setTimeout(()=>child.kill('SIGKILL'),15000);
    let out='',err='';
    child.stdout.on('data',b=>{out+=b;if(out.length>65536)child.kill('SIGKILL')});
    child.stderr.on('data',b=>{err+=b;if(err.length>65536)child.kill('SIGKILL')});
    child.once('error',reject);
    child.once('close',(code,signal)=>{
      clearTimeout(timer);
      if(offline && code===1 && /not logged in/i.test(err+out))return resolve('AUTH_REQUIRED');
      if(offline || signal || code!==0 || out.length>65536)return reject(Error());
      try{resolve(JSON.parse(out))}catch{reject(Error())}
    });
  });
}
function verify(r,model){
  assert(r.subtype==='success' && !r.is_error && r.num_turns===1);
  assert(/^\s*\{\s*"sum"\s*:\s*5\s*\}\s*$/.test(r.result));
  assert.deepEqual(Object.keys(r.modelUsage),[model]);
  const m=r.modelUsage[model];
  assert(number(m.outputTokens) && m.outputTokens<=32 && m.webSearchRequests===0);
  assert(number(r.total_credits) && r.total_credits>0 && r.total_credits<=6);
}
async function main(){
  assert(process.platform==='linux' && process.arch==='x64' && process.getuid()===10001);
  assert.deepEqual(readdirSync('/tmp'),[]);
  if(offline){
    assert.deepEqual(Object.keys(networkInterfaces()),['lo']);
    const sample={subtype:'success',num_turns:1,result:'{"sum":5}',total_credits:1,
      modelUsage:{fixture:{outputTokens:5,webSearchRequests:0}}};
    verify(sample,'fixture');
    assert.throws(()=>verify({...sample,num_turns:2},'fixture'));
    assert.throws(()=>verify(sample,'other'));
    console.log(await once(null,'offline-fixture'));
    return;
  }
  assert((gate==='--approved-once-residual-risk' || (both && mode==='once' && id==='qfmodel')) && !process.stdin.isTTY);
  assert(mode==='catalog'?process.argv.length===4:
    mode==='once' && process.argv.length===5 && valid(id) && !/auto/i.test(id));
  const secret=readFileSync(0,'utf8').trim();
  assert(secret && !/\s/.test(secret));
  const d=await startDaemon({launchMode:'process',pathToQoderCLIExecutable:bin,
    auth:accessToken(secret),stderr:()=>{},initializeTimeoutMs:8000});
  try{
    assert.equal((await d.listSessions()).length,0);
    const start=await usage(d);
    const models=await d.getModels({fetchStrategy:'live'});
    const eligible=models.filter(m=>valid(m.value) && m.source==='system' && m.isEnabled===true);
    const before=await usage(d);
    console.log({start,before,eligible:eligible.map(m=>m.value),other:models.length-eligible.length});
    if(mode==='catalog')return;
    assert.deepEqual(start,before);
    const selected=eligible.find(m=>m.value===id);
    assert(selected);
    if(id==='qfmodel'){
      assert(selected.supportsDisabled===true && selected.displayName==='Qwen3.8-Flash');
      assert(selected.promotion?.active===true && selected.priceFactor===0.04);
    }
    assert(before.exceeded===false && before.plan.remaining>=6);
    if(both) assert(number(before.addon.remaining) && /^credits?$/i.test(before.addon.unit));
    else assert(before.addon.remaining===0);
    assert(/^credits?$/i.test(before.plan.unit));
    let r;
    try{r=await once(secret,id)}
    finally{
      const after=await usage(d);
      console.log({after,sessionCredits:number(r?.total_credits)?r.total_credits:null});
      assert(number(after.plan.remaining) && after.plan.unit===before.plan.unit);
      assert(number(after.addon.remaining) && after.addon.unit===before.addon.unit);
      const planDelta=before.plan.remaining-after.plan.remaining;
      const addonDelta=before.addon.remaining-after.addon.remaining;
      assert(planDelta>=0 && addonDelta>=0);
      if(!both) assert.deepEqual(before.addon,after.addon);
      assert(Math.abs(planDelta+addonDelta-r?.total_credits)<1e-6);
      console.log({planDelta,addonDelta});
    }
    verify(r,id);
    assert.equal((await d.listSessions()).length,0);
    console.log('Result and pool deltas match. Independent tool and request checks still required.');
  }finally{await shutdownDaemon()}
}
const deadline=setTimeout(()=>process.exit(3),45000);
try{await main()}catch{
  console.error('STOP: precondition, unexpected result or unresolved charge. No retry.');
  process.exitCode=2;
}finally{clearTimeout(deadline)}
