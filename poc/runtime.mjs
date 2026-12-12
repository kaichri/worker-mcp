// Run from /opt via stdin only in the isolated test image.
import assert from 'node:assert/strict';
import {readFileSync,readdirSync} from 'node:fs';
import {networkInterfaces} from 'node:os';
import {setTimeout as sleep} from 'node:timers/promises';
const read=p=>readFileSync(p,'utf8').trim();
const since=t=>Math.round(performance.now()-t);
const mib=n=>+(n/1048576).toFixed(1);
const mem=name=>mib(+read('/sys/fs/cgroup/memory.'+name));
const children=()=>read('/proc/self/task/'+process.pid+'/children').split(' ').filter(Boolean);
assert.equal(process.getuid(),10001);
assert.deepEqual(Object.keys(networkInterfaces()),['lo']);
assert.match(read('/proc/self/status'),/CapEff:\s+0+\n/);
assert.match(read('/proc/self/status'),/NoNewPrivs:\s+1/);
assert.equal(readdirSync('/tmp').length,0);
import {ChildProcess} from 'node:child_process';
const original=ChildProcess.prototype.spawn;
ChildProcess.prototype.spawn=function(opts){
  this.once('exit',(code,signal)=>console.log({pid:this.pid,code,signal}));
  return original.call(this,opts);
};
const legacy=process.argv.includes('legacy');
const watchdog=setTimeout(()=>process.exit(3),60000);
const sdk=await import('@qoder-ai/qoder-agent-sdk');
console.log({node:process.version,importMs:Math.round(performance.now()),legacy,hostAvx2:/\bavx2\b/.test(read('/proc/cpuinfo')),baseMiB:mem('current')});
for(let i=1;i<=(legacy?1:2);i++){
  const t=performance.now();
  const d=await sdk.startDaemon({launchMode:'process',pathToQoderCLIExecutable:legacy?'/opt/legacy':'/opt/qodercli',
    initializeTimeoutMs:25000,stderr:s=>{if(legacy)console.log(s.slice(0,120))}});
  const readyMs=since(t);
  const pid=children();
  assert(pid.length);
  const sessions=(await d.listSessions()).length;
  assert.equal(sessions,0);
  await sleep(350);
  const activeMiB=mem('current');
  const rssKiB=[process.pid,...pid].map(p=>+read('/proc/'+p+'/status').match(/VmRSS:\s+(\d+)/)[1]);
  console.log({i,pid,state:d.state,readyMs,sessions,activeMiB,rssKiB});
  const t2=performance.now();
  await sdk.shutdownDaemon();
  for(let n=0;children().length && n<50;n++)await sleep(50);
  console.log({shutdownMs:since(t2),state:d.state,children:children(),peakMiB:mem('peak')});
  assert.equal(children().length,0);
}
console.log('tmp files',readdirSync('/tmp',{recursive:true,withFileTypes:true}).filter(x=>x.isFile()).map(x=>x.name).slice(0,20));
clearTimeout(watchdog);
