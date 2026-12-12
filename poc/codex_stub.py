"""Offline Codex app-server smoke test. No turn/start, no account or model calls."""
import json, os, shutil, ssl, subprocess, tempfile, threading, secrets
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.request import Request, build_opener, HTTPSHandler, ProxyHandler
from urllib.error import HTTPError

token = secrets.token_hex(24)
seen = []
class Stub(BaseHTTPRequestHandler):
    def log_message(self, *args): pass
    def do_GET(self): self.send_error(405)
    def do_POST(self):
        if self.path != '/mcp': return self.send_error(404)
        if self.headers.get('Origin') not in (None, 'https://localhost'):
            return self.send_error(403)
        auth = self.headers.get('Authorization')
        if auth == 'Bearer readonly': return self.send_error(403)
        if auth != 'Bearer '+token: return self.send_error(401)
        if seen.count('tools/call') >= 2: return self.send_error(429)
        msg = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        method = msg['method']
        seen.append(method)
        if 'id' not in msg:
            self.send_response(202)
            self.end_headers()
            return
        if method == 'initialize':
            result = dict(protocolVersion=msg['params']['protocolVersion'],capabilities={'tools':{}},
                          serverInfo=dict(name='isolated',version='0'))
        elif method == 'tools/list':
            result = {'tools':[dict(name='worker_execute',description='Offline constant',
                                   inputSchema={'type':'object','properties':{}})]}
        elif method == 'tools/call' and msg['params']['name']=='worker_execute':
            result = {'content':[dict(type='text',text='stub-ok')]}
        else: result = {'resources':[],'resourceTemplates':[]}
        body = json.dumps(dict(jsonrpc='2.0',id=msg['id'],result=result)).encode()
        self.send_response(200)
        self.send_header('Content-Type','application/json')
        self.send_header('Content-Length',str(len(body)))
        self.end_headers()
        self.wfile.write(body)

def run(home):
    global token
    openssl = shutil.which('openssl') or r'C:\Program Files\Git\usr\bin\openssl.exe'
    exe = shutil.which('codex.exe')
    if not exe:
        exe = next(Path(shutil.which('codex.cmd')).parent.glob('node_modules/@openai/codex/**/bin/codex.exe'))
    cert, key = home/'cert.pem', home/'key.pem'
    subprocess.run([openssl,'req','-x509','-newkey','rsa:2048','-nodes','-days','1',
                    '-subj','/CN=localhost','-addext','keyUsage=critical,keyCertSign,cRLSign',
                    '-keyout',key,'-out',cert],check=True,stderr=subprocess.DEVNULL)
    (home/'ext').write_text('subjectAltName=IP:127.0.0.1\n'+'basicConstraints=CA:FALSE\n')
    subprocess.run([openssl,'req','-new','-newkey','rsa:2048','-nodes','-subj','/CN=localhost',
                    '-keyout',home/'leaf.key','-out',home/'leaf.csr'],check=True,stderr=subprocess.DEVNULL)
    subprocess.run([openssl,'x509','-req','-in',home/'leaf.csr','-CA',cert,'-CAkey',key,
                    '-CAcreateserial','-days','1','-extfile',home/'ext','-out',home/'leaf.pem'],check=True,stderr=subprocess.DEVNULL)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(home/'leaf.pem',home/'leaf.key')
    def start(port):
        server = ThreadingHTTPServer(('127.0.0.1',port),Stub)
        server.socket = ctx.wrap_socket(server.socket,server_side=True)
        threading.Thread(target=server.serve_forever,daemon=True).start()
        return server
    srv = start(0)
    port = srv.server_port
    url = f'https://127.0.0.1:{port}/mcp'
    client = build_opener(ProxyHandler({}),HTTPSHandler(context=ssl.create_default_context(cafile=str(cert))))
    def rejected(headers,status):
        try: client.open(Request(url,b'{}',headers),timeout=3)
        except HTTPError as e:
            assert e.code == status, e.code
            return
        raise AssertionError('expected rejection')
    old = token
    token = secrets.token_hex(24)
    rejected({},401)
    rejected({'Authorization':'Bearer '+old},401)
    rejected({'Authorization':'Bearer readonly'},403)
    rejected({'Authorization':'Bearer '+token,'Origin':'https://invalid.example'},403)
    print('TLS negative checks OK')
    (home/'config.toml').write_text(f'''model_provider="offline"
[model_providers.offline]
name="offline"
base_url="http://127.0.0.1:1/v1"
wire_api="responses"
[features]
plugins=false
[analytics]
enabled=false
[mcp_servers.probe]
url="{url}"
bearer_token_env_var="STUB_BEARER"
''')
    env = {k:os.environ[k] for k in ('SystemRoot','PATH','WINDIR') if k in os.environ}
    env.update(HTTPS_PROXY='http://127.0.0.1:1',HTTP_PROXY='http://127.0.0.1:1',NO_PROXY='127.0.0.1,localhost',GIT_CONFIG_NOSYSTEM='1',CODEX_HOME=str(home),HOME=str(home),USERPROFILE=str(home),TEMP=str(home),TMP=str(home),
               CODEX_CA_CERTIFICATE=str(cert),SSL_CERT_FILE=str(cert),STUB_BEARER=token)
    p = subprocess.Popen([exe,'app-server'],env=env,cwd=home,stdin=subprocess.PIPE,
                         stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True,encoding='utf8')
    timer = threading.Timer(25,p.kill)
    timer.start()
    def rpc(method,params,idx=None):
        data = dict(jsonrpc='2.0',method=method,params=params)
        if idx is not None: data['id']=idx
        p.stdin.write(json.dumps(data)+'\n')
        p.stdin.flush()
        if idx is None: return
        for line in p.stdout:
            r = json.loads(line)
            if r.get('id')==idx and 'method' not in r:
                if 'error' in r: raise RuntimeError(method,r['error']['code'])
                return r['result']
        raise RuntimeError(method,'timeout or exit')
    try:
        rpc('initialize',dict(clientInfo=dict(name='probe',version='0.1'),capabilities=dict(experimentalApi=True)),1)
        rpc('initialized',{})
        tid=rpc('thread/start',dict(ephemeral=True,cwd=str(home),approvalPolicy='never',sandbox='read-only'),2)['thread']['id']
        status=rpc('mcpServerStatus/list',dict(threadId=tid),3)
        if 'worker_execute' not in json.dumps(status): raise RuntimeError('no discovery',seen)
        for i in [4,5]:
            if i==5:
                srv.shutdown()
                srv.server_close()
                srv=start(port)
            result=rpc('mcpServer/tool/call',dict(threadId=tid,server='probe',tool='worker_execute',arguments={}),i)
            if 'stub-ok' not in json.dumps(result): raise RuntimeError('call failed',seen)
        rejected({'Authorization':'Bearer '+token},429)
        assert seen.count('tools/call')==2
        print('Codex TLS bearer + restart OK',seen)
    finally:
        timer.cancel()
        p.stdin.close()
        try: p.wait(timeout=3)
        except subprocess.TimeoutExpired:
            p.kill()
            p.wait()
        srv.shutdown()
        srv.server_close()

if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as folder:
        run(Path(folder))
