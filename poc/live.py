"""Run one manual, isolated qualification step. No credential files or host mounts."""
import ipaddress, json, secrets, socket, subprocess, sys
from pathlib import Path
from contextlib import contextmanager

NODE='node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8'
QODER='sha256:77d2c34a681ba3b9d384437cf8c5594c69b7f61f004afcf9c110cea9bb83f010'
HOSTS={'A':['api.qoder.sh','api.qoder.com'],'C':['openrouter.ai']}
HOSTS['B']=HOSTS['A']
HOSTS['C-Usage']=HOSTS['C']
limits=['--pull=never','--rm','--init','--platform','linux/amd64','--read-only',
        '--tmpfs','/tmp:rw,noexec,nosuid,size=32m','--user','10001:10001','--cap-drop','ALL',
        '--security-opt','no-new-privileges','--pids-limit','64','--memory','512m',
        '--cpus','1','--log-driver','none']
relay="""
const net=require('node:net');
const ip=process.argv[1];
net.createServer(client=>{
 const upstream=net.connect(443,ip);
 for(const s of [client,upstream]){
   s.setTimeout(30000,()=>s.destroy());
   s.on('error',()=>s.destroy());
   s.on('close',()=>{upstream.destroy();client.destroy()});
 }
 client.pipe(upstream).pipe(client);
}).listen(443,'0.0.0.0');
setTimeout(()=>process.exit(),180000);
"""
preflight="""
import {readFileSync} from 'node:fs';
import {connect} from 'node:tls';
import {lookup} from 'node:dns/promises';
import assert from 'node:assert/strict';
assert(!readFileSync('/proc/net/route','utf8').match(/^\\S+\\s+00000000\\s/m));
await assert.rejects(lookup('example.com'));
for(const host of process.argv.slice(2)){
  await new Promise((ok,fail)=>{
    const s=connect({host,port:443,servername:host},()=>{s.end();ok()});
    s.on('error',fail);s.setTimeout(6000,()=>s.destroy(Error('timeout')));
  });
}
console.log('TLS OK');
"""
def docker(*args,body=None,timeout=25,with_status=False):
    p=subprocess.run(['docker',*args],input=body,capture_output=True,timeout=timeout)
    if p.returncode and body is None:
        raise RuntimeError(p.stderr.decode(errors='replace')[:320])
    output=p.stdout.decode(errors='replace').strip()
    return (output,p.returncode) if with_status else output

@contextmanager
def isolated(kind):
    name='worker-check-'+secrets.token_hex(6)
    networks=[]
    relays=[]
    try:
        for net,opts in [(name,['--internal','-o','com.docker.network.bridge.gateway_mode_ipv4=isolated']),
                         (name+'-out',[])]:
            docker('network','create',*opts,net)
            networks.append(net)
        for host in HOSTS[kind]:
            ip=socket.gethostbyname(host)
            if not ipaddress.ip_address(ip).is_global: raise ValueError('Non-public destination')
            rid=docker('run','-d',*limits,'--network',name+'-out','--network',
                       'name='+name+',alias='+host,NODE,'node','-e',relay,ip)
            relays.append(rid)
        flags=['--network',name,'--dns','127.0.0.1']
        if docker('run',*limits,*flags,NODE,'node','--input-type=module','-e',preflight,'-',*HOSTS[kind])!='TLS OK':
            raise RuntimeError('Isolation test failed')
        yield flags
    finally:
        for rid in relays:
            docker('stop','-t','1',rid)
        for net in reversed(networks):
            docker('network','rm',net)

def ask(kind):
    import tkinter as tk
    from tkinter.simpledialog import askstring
    root=tk.Tk()
    root.withdraw()
    root.attributes('-topmost',True)
    label=('A · Qoder Lite – nur Katalog und Kontingent\nTest-PAT, keine Zukäufe oder automatische Aufladung'
           if kind=='A' else 'C · OpenRouter – eine Inferenz über Azure, ZDR\nNeuer Test-Key, 0,08 USD ohne Reset, mit Ablauf\nKeine Aufladung, kein BYOK oder Produktionsschlüssel')
    if kind=='B':
        label='B · Qoder Lite – genau ein Qwen3.8-Flash-Auftrag\nTest-PAT nur bei deaktivierten Zusatzkäufen, Pay-as-you-go\nund automatischer Aufladung. Keine parallele Nutzung.'
    if kind=='C-Usage':
        label='Nur Kostenabgleich – keine Inferenz\nDenselben 0,08-USD-Schlüssel wie beim erfolgreichen Test C verwenden.'
    value=askstring('Worker MCP · Test '+kind,label+'\nBei fehlenden Voraussetzungen abbrechen.',show='*',parent=root)
    root.destroy()
    return value

if __name__=='__main__':
    kind=sys.argv[1]
    if kind not in HOSTS or sys.argv[2:] not in (['check'],['manual']): raise SystemExit(2)
    if sys.argv[2]=='check':
        with isolated(kind): print(kind,'TLS OK, no default route, external DNS blocked',flush=True)
    else:
        token=ask(kind)
        if not token or any(x.isspace() for x in token): raise SystemExit('Cancelled')
        file,image,args=(('discovery.mjs',QODER,[]) if kind=='A' else
                         ('probe.mjs',NODE,['router','--approved-isolated-budget-verified','openai/gpt-4.1-nano','azure','Azure']))
        if kind=='B':
            file,image,args='qoder-once.mjs',QODER,['once','--approved-once-both-included-pools','qfmodel']
        code=Path(__file__).with_name(file).read_text(encoding='utf8')
        if kind=='C-Usage':
            args=[]
            code="""import {readFileSync} from 'node:fs';
const token=readFileSync(0,'utf8').trim();
const r=await fetch('https://openrouter.ai/api/v1/key',{method:'GET',redirect:'error',
  headers:{Authorization:'Bearer '+token},signal:AbortSignal.timeout(15000)});
if(!r.ok)console.log(JSON.stringify({status:r.status}));
else {
 const {data:k}=await r.json();
 if(k.limit!==0.08 || k.limit_reset!==null || k.is_management_key!==false)throw Error();
 console.log(JSON.stringify({usage:Number.isFinite(k.usage)?k.usage:null,
     remaining:Number.isFinite(k.limit_remaining)?k.limit_remaining:null}));
}"""
        with isolated(kind) as flags:
            result,rc=docker('run','-i',*limits,*flags,image,'node','--input-type=module','-e',code,'-',*args,
                          body=token.encode(),timeout=85,with_status=True)
            if not result or token in result: raise SystemExit('No safe result. Do not retry.')
            data=json.loads(result)
            print(json.dumps(data,ensure_ascii=True),flush=True)
            if rc: raise SystemExit(rc)
