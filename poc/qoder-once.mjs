// Supervised experiment only. Never pass a token on argv.
import assert from 'node:assert/strict';
import {spawn,ChildProcess} from 'node:child_process';
import {networkInterfaces} from 'node:os';
import {readFileSync,readdirSync} from 'node:fs';
import {accessToken,startDaemon,shutdownDaemon} from '@qoder-ai/qoder-agent-sdk';

const [mode,gate,id]=process.argv.slice(2);
const offline=mode==='offline';
const both=gate==='--approved-once-both-included-pools';
const report={test:'B',launched:false,exits:[]};
const initial=performance.now();
const metric=name=>Number(readFileSync('/sys/fs/cgroup/'+name,'utf8').trim());
const mib=n=>+(n/1048576).toFixed(2);
const CPU=()=>Number(readFileSync('/sys/fs/cgroup/cpu.stat','utf8').match(/usage_usec (\d+)/)[1]);
const spawnOriginal=ChildProcess.prototype.spawn;
ChildProcess.prototype.spawn=function(opts){
  this.once('exit',(code,signal)=>report.exits.push({pid:this.pid,code,signal}));
  return spawnOriginal.call(this,opts);
};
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
    assert(!report.launched);
    report.launched=true;
    const t=performance.now();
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
      Object.assign(report,{cliMs:Math.round(performance.now()-t),status:code,signal});
      const msg=err+' '+out;
      if(/not logged in|authentication failed/i.test(msg))report.failure='auth';
      else if(/timeout|timed out/i.test(msg))report.failure='timeout';
      else if(/ENOTFOUND|EAI_AGAIN|ECONN|network error/i.test(msg))report.failure='network';
      else if(/unknown option|invalid argument/i.test(msg))report.failure='arguments';
      if(offline && code===1 && /not logged in/i.test(err+out))return resolve('AUTH_REQUIRED');
      if(offline || signal || code!==0 || out.length>65536)return reject(Error());
      try{
        const data=JSON.parse(out);
        resolve(Array.isArray(data)?data.findLast(x=>x.type==='result'):data);
      }catch{report.failure='format';reject(Error())}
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
  report.stage='daemon';
  const d=await startDaemon({launchMode:'process',pathToQoderCLIExecutable:bin,
    auth:accessToken(secret),stderr:()=>{},initializeTimeoutMs:8000});
  try{
    assert.equal((await d.listSessions()).length,0);
    report.stage='catalog';
    const start=await usage(d);
    const models=await d.getModels({fetchStrategy:'live'});
    const eligible=models.filter(m=>valid(m.value) && m.source==='system' && m.isEnabled===true);
    const before=await usage(d);
    report.before=before;
    report.stage='selection';
    if(mode==='catalog')return;
    assert.deepEqual(start,before);
    const selected=eligible.find(m=>m.value===id);
    assert(selected);
    if(id==='qfmodel'){
      assert(selected.supportsDisabled===true && selected.displayName==='Qwen3.8-Flash');
      const factors=eligible.filter(m=>m.value!=='auto' && !m.isFree && number(m.priceFactor) && m.priceFactor>0);
      report.factor=selected.priceFactor;
      report.promo=selected.promotion?.active;
      report.model=id;
      assert(report.promo===true && number(report.factor) && report.factor>0);
      assert(report.factor===Math.min(...factors.map(m=>m.priceFactor)));
    }
    assert(before.exceeded===false && before.plan.remaining>=6);
    if(both) assert(number(before.addon.remaining) && /^credits?$/i.test(before.addon.unit));
    else assert(before.addon.remaining===0);
    assert(/^credits?$/i.test(before.plan.unit));
    report.stage='cli';
    report.preMiB=mib(metric('memory.current'));
    let r;
    try{r=await once(secret,id)}
    finally{
      const after=await usage(d);
      report.after=after;
      const modelUse=r?.modelUsage??{};
      const keys=Object.keys(modelUse);
      const m=modelUse[keys[0]]??{};
      const n=x=>number(x)?x:null;
      Object.assign(report,{sessionCredits:n(r?.total_credits),sumOK:/^\s*\{\s*"sum"\s*:\s*5\s*\}\s*$/.test(r?.result),
        models:keys.filter(valid),turns:n(r?.num_turns),input:n(m.inputTokens??r?.usage?.input_tokens),
        output:n(m.outputTokens??r?.usage?.output_tokens),searches:n(m.webSearchRequests),durationMs:n(r?.duration_ms)});
      report.sessions=(await d.listSessions()).length;
      assert(number(after.plan.remaining) && after.plan.unit===before.plan.unit);
      assert(number(after.addon.remaining) && after.addon.unit===before.addon.unit);
      const planDelta=before.plan.remaining-after.plan.remaining;
      const addonDelta=before.addon.remaining-after.addon.remaining;
      Object.assign(report,{planDelta,addonDelta});
      if(r)report.stage='reconcile';
      assert(planDelta>=0 && addonDelta>=0);
      if(!both) assert.deepEqual(before.addon,after.addon);
      assert(Math.abs(planDelta+addonDelta-r?.total_credits)<1e-6);
      report.stage='verify';
    }
    verify(r,id);
    assert.equal(report.sessions,0);
    report.stage='matched';
  }finally{
    const t=performance.now();
    await shutdownDaemon();
    report.shutdownMs=Math.round(performance.now()-t);
    report.state=d.state;
  }
}
const deadline=setTimeout(()=>process.exit(3),45000);
try{await main()}catch{
  console.error('STOP: precondition, unexpected result or unresolved charge. No retry.');
  process.exitCode=2;
}finally{
  clearTimeout(deadline);
  if(!offline){
    Object.assign(report,{peakMiB:mib(metric('memory.peak')),cpuMs:Math.round(CPU()/1000),
      elapsedMs:Math.round(performance.now()-initial),children:readFileSync('/proc/self/task/'+process.pid+'/children','utf8').trim().length>0,
      oom:readFileSync('/sys/fs/cgroup/memory.events','utf8').includes('oom_kill 0')===false});
    console.log(JSON.stringify(report));
  }
}
