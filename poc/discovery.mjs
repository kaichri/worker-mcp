// Test A only: there is no query, prompt or completion path here.
import {readFileSync,readdirSync,mkdirSync} from 'node:fs';
import {spawn} from 'node:child_process';
import assert from 'node:assert/strict';
import {startDaemon,shutdownDaemon,accessToken} from '@qoder-ai/qoder-agent-sdk';
const numeric=x=>Number.isFinite(x)?x:null;
const bool=x=>typeof x==='boolean'?x:null;
const clean=x=>typeof x==='string' && /^[\p{L}\p{N} ._/:@()+×%,·-]{1,100}$/u.test(x)?x:null;
const strings=x=>Array.isArray(x)?x.map(clean).filter(Boolean):null;
const quota=b=>b?{total:numeric(b.total),used:numeric(b.used),remaining:numeric(b.remaining),
  percent:numeric(b.percentage),unit:clean(b.unit)}:null;
function usage(u){
  assert(u);
  return {plan:quota(u.userQuota),addon:quota(u.addOnQuota),expiresAt:numeric(u.expiresAt),
    percent:numeric(u.totalUsagePercentage),exceeded:bool(u.isQuotaExceeded)};
}
function model(m){
  const p=m.promotion;
  return {id:clean(m.value),canonical:clean(m.modelId),name:clean(m.displayName),
    enabled:bool(m.isEnabled),free:bool(m.isFree),factor:numeric(m.priceFactor),
    original:numeric(m.originalPriceFactor),reasoning:bool(m.isReasoning),efforts:strings(m.efforts),
    defaultEffort:clean(m.defaultEffort),canDisable:bool(m.supportsDisabled),scene:clean(m.scene),
    maxInput:numeric(m.maxInputTokens),maxOutput:numeric(m.maxOutputTokens),tags:strings(m.tags),
    restrictions:m.strategies?.map(x=>[clean(x.tag),bool(x.enabled),clean(x.disabled_message_key)])??null,
    promo:p?{active:bool(p.active),factor:numeric(p.discount_factor),label:clean(p.badge?.en),
      start:clean(p.window_start),end:clean(p.window_end),zone:clean(p.timezone)}:null};
}
function compare(token,rows){
  mkdirSync('/tmp/cli',{mode:0o700});
  return new Promise(resolve=>{
    const child=spawn('/opt/qodercli',['--list-models'],{
      cwd:'/tmp/cli',stdio:['ignore','pipe','pipe'],env:{HOME:'/tmp/cli',PATH:'/usr/bin:/bin',
        QODER_PERSONAL_ACCESS_TOKEN:token}});
    let raw='',notes='';
    child.stderr.on('data',b=>{notes+=b;if(notes.length>524288)child.kill('SIGKILL')});
    const timer=setTimeout(()=>child.kill('SIGKILL'),12000);
    child.stdout.on('data',b=>{raw+=b;if(raw.length>524288)child.kill('SIGKILL')});
    child.once('error',()=>resolve({status:'failed'}));
    child.once('close',(code,signal)=>{
      clearTimeout(timer);
      if(code!==0 || signal)return resolve({status:signal?'timeout or overflow':'failed'});
      try{
        const data=JSON.parse(raw);
        const list=Array.isArray(data)?data:data.models;
        const ids=list.map(x=>clean(typeof x==='string'?x:x.value??x.modelId??x.id)).filter(Boolean);
        if(!ids.length)throw Error();
        resolve({status:'json',ids});
      }catch{
        // Match only known labels. Never emit raw terminal text or user identifiers.
        const norm=s=>s.toLowerCase().replace(/\x1b\[[0-9;]*m/g,'').replace(/[^a-z0-9]+/g,'');
        const text=norm(raw+'\n'+notes);
        const seen=rows.filter(x=>[x.name,x.id].some(k=>k && text.includes(norm(k)))).map(x=>x.id);
        resolve({status:'unstructured, matches only',seen,stdoutBytes:raw.length,stderrBytes:notes.length,
          loginRequired:/not logged in/i.test(raw+notes)});
      }
    });
  });
}
const t=performance.now();
const result={test:'A',stage:'start'};
const timer=setTimeout(()=>process.exit(3),55000);
async function run(){
  assert(process.getuid()===10001 && readdirSync('/tmp').length===0 && !process.stdin.isTTY);
  const token=readFileSync(0,'utf8').trim();
  assert(token && !/\s/.test(token));
  try{
    const d=await startDaemon({launchMode:'process',pathToQoderCLIExecutable:'/opt/qodercli',
      auth:accessToken(token),stderr:()=>{},initializeTimeoutMs:10000});
    assert.equal((await d.listSessions()).length,0);
    result.stage='quota';
    result.before=usage(await d.getUsageInfo());
    result.stage='models';
    const all=await d.getModels({fetchStrategy:'live'});
    result.models=all.filter(m=>m.source==='system' || !m.source).map(m=>({...model(m),source:clean(m.source)}));
    result.nonSystemExcluded=all.length-result.models.length;
    result.stage='comparison';
    const mid=usage(await d.getUsageInfo());
    assert.deepEqual(mid,result.before);
    result.cli=await compare(token,result.models);
    result.stage='after';
    result.after=usage(await d.getUsageInfo());
    result.stable=JSON.stringify(result.after)===JSON.stringify(result.before);
    result.stage='done';
  }catch{result.incomplete=true}
  finally{await shutdownDaemon()}
  result.elapsedMs=Math.round(performance.now()-t);
  const output=JSON.stringify(result);
  assert(!output.includes(token));
  console.log(output);
}
try{await run()}catch{console.log('{"test":"A","incomplete":true}')}
finally{clearTimeout(timer)}
