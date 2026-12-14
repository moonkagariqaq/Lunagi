"""Offline only. Python TLS endpoint, OpenSSL wire codec and synthetic account."""
import sys, json, re, ssl, subprocess as sp, tempfile, threading, hashlib, os
from pathlib import Path
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from xml.etree import ElementTree as ET
os.chdir(Path(__file__).resolve().parents[1])
assert Path("Moonlight-I.exe").exists()
profile=Path("Profile.cs").read_text()
keys=[bytes(map(int,x.split(","))) for x in re.findall(r"new byte\[\] \{([^}]+)",profile)]
first,second,iv=keys[:3]
algo=b"CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E"
def layer(data,key,dec):
    if dec:
        assert data[:16]==iv
        data=data[16:]
    b=sp.check_output(["openssl","enc","-aes-128-cbc","-nopad","-nosalt","-K",key.hex(),"-iv",iv.hex(),"-d" if dec else "-e"],input=data)
    return b if dec else iv+b

def seal(message):
    b=("<response>"+message+"</response>").encode()
    if algo==tea:return sp.check_output([str(Path('TeaOracle.exe').resolve()),'e'],input=b)
    b+=bytes(-len(b)%16)
    return layer(layer(b,first,False),second,False).hex().upper().encode()

class Handler(BaseHTTPRequestHandler):
    def log_message(self,*args): pass
    def do_GET(self):
        if scenario in ('route','routeForeign') and self.path=='/index.cgi':
            self.send_response(302)
            self.send_header('Location','/landing' if scenario=='route' else 'https://other.invalid/landing')
            self.send_header('SchoolId','campus01')
            self.send_header('CDC-Area','zone1')
            self.end_headers()
            return
        if scenario=='route':
            assert self.path=='/landing' and self.headers['CDC-SchoolId']=='campus01'
            assert self.headers['CDC-Area']=='zone1'
        else:assert self.path=='/index.cgi'
        dest='http://121.8.177.212:7001' if scenario=='downgrade' else origin
        page=portal(dest).encode()
        self.send_response(200)
        if scenario=='route':
            self.send_header('CDC-Domain','campus.example')
            self.send_header('Area','old')
            self.send_header('CDC-Area','zone2')
        self.send_header('Content-Length',str(len(page)));self.end_headers()
        self.wfile.write(page)
    def do_POST(self):
        try:
            if not paths: ids.clear()
            ids.add(self.headers['Client-ID'])
            assert len(ids)==1
            global first,second,iv,algo
            n=len(paths)
            if scenario in ('refresh','switch','badprefix','shortfield','teaUpdate') and n>=2:n-=1
            if scenario=='loop' and n==2:n=1
            paths.append(self.path)
            if scenario=='route':
                assert [self.headers['CDC-'+k] for k in ('SchoolId','Area','Domain')]==['campus01','zone2','campus.example']
            data=self.rfile.read(int(self.headers['Content-Length']))
            assert self.headers['CDC-Checksum']==hashlib.md5(data).hexdigest()
            assert self.path==['/ticket','/ticket','/login','/keep','/logout'][n]
            assert self.headers['Algo-ID']==(algo.decode() if n else '00000000-0000-0000-0000-000000000000')
            if scenario=='redirect':
                self.send_response(307);self.send_header('Location','/other');self.end_headers();return
            update=n==1 and (scenario=='loop' or (scenario in ('refresh','switch','badprefix','shortfield','teaUpdate') and len(paths)==2))
            if update or n==0:
                if n==0:assert data==self.headers['Algo-ID'].encode()
                if update and scenario=='teaUpdate':algo=tea
                if update and scenario=='switch':
                    first,second,iv=keys[3:]
                    algo=windows
                prefix=b'BAD' if (update and scenario=='badprefix') or (n==0 and scenario=='badinit') else b'001'
                body=prefix+bytes([64])+b'x'*64+bytes([36])+(algo if scenario!='unknown' else b'00000000-0000-0000-0000-000000000001')
                if update and scenario=='shortfield':body=body[:-1]
            else:
                assert b'fiction' not in data
                if algo==tea:raw=sp.check_output([str(Path('TeaOracle.exe').resolve()),'d'],input=data)
                else:raw=layer(layer(bytes.fromhex(data.decode()),second,True),first,True).rstrip(bytes(1))
                x=ET.fromstring(raw)
                assert x.tag=='request' and x.findtext('client-id')==self.headers['Client-ID']
                if n==2:
                    assert x.findtext('userid')==cfg['User'] and x.findtext('passwd')==cfg['Password']
                    assert x.find('mac') is None
                else:
                    assert x.find('passwd') is None and x.find('userid') is None
                if n>1:assert x.findtext('ticket')=='fake&one'
                keep='https://other.invalid/keep' if scenario in ('foreign','trustedForeign') else origin+'/keep'
                reply=['','<ticket>fake&amp;one</ticket>',f'<keep-url>{keep}</keep-url><term-url>{origin}/logout</term-url><keep-retry>60</keep-retry>','<interval>45</interval>',''][n]
                if n==1 and scenario=='duplicate':reply+='<ticket>other</ticket>'
                if n==3 and scenario=='badbeat':reply='<interval>0</interval>'
                if n==4 and scenario=='closed':
                    self.close_connection=True
                    return
                body=seal('<response-code>0</response-code>'+reply)
                if n==4 and scenario=='empty':body=b''
            self.send_response(200)
            if update or n==0 or (scenario=='login200' and n==2):self.send_header('Error-Code','200')
            self.send_header('Content-Length',str(len(body)));self.end_headers()
            self.wfile.write(body)
        except Exception as error:
            errors.append(type(error).__name__)
            self.send_error(500)

def portal(url):
    return ('<!--//config.campus.js.chinatelecom.com<config><ticket-url><![CDATA['+url+'/ticket]]></ticket-url>'
            '<auth-url><![CDATA['+url+'/login]]></auth-url></config>//config.campus.js.chinatelecom.com-->')
legacy=algo
tea=b'0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64'
windows=b'0E045477-EF58-46D8-BEE5-8D9D577C91F3'
ids=set()
with tempfile.TemporaryDirectory() as tmp:
    t=Path(tmp)
    key,cert,der,runner=[str(t/v) for v in ['key.pem','cert.pem','cert.der','Test.exe']]
    sp.check_call(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','1','-subj','/CN=127.0.0.1','-addext','subjectAltName=IP:127.0.0.1','-keyout',key,'-out',cert],stderr=sp.DEVNULL)
    sp.check_call(['openssl','x509','-in',cert,'-outform','DER','-out',der])
    csc=Path(os.environ['WINDIR'])/'Microsoft.NET/Framework64/v4.0.30319/csc.exe'
    sp.check_call([str(csc),'/nologo','/optimize+','/platform:x64','/main:Loopback','/out:'+runner,'/r:System.Xml.Linq.dll','/r:System.Web.Extensions.dll','Profile.cs','Portal.cs','Wire.cs','Session.cs','TrustPolicy.cs','Program.cs',str(Path('tests/Loopback.cs'))])
    srv=ThreadingHTTPServer(('127.0.0.1',0),Handler)
    tls=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert,key)
    srv.socket=tls.wrap_socket(srv.socket,server_side=True)
    threading.Thread(target=srv.serve_forever,daemon=True).start()
    origin='https://127.0.0.1:'+str(srv.server_port)
    original=[('pinnedSelfSigned',0,'negotiate'),('missingPin',0,'negotiate'),('downgrade',0,'configuration'),('refresh',6,'confirmed'),('switch',6,'confirmed'),('windows',5,'confirmed'),('loop',3,'negotiation_loop'),('login200',3,'login'),('untrusted',0,'negotiate'),('http',0,'configuration'),('unknown',1,'unsupported_algorithm'),('redirect',1,'negotiate'),('duplicate',2,'ticket'),('foreign',3,'login'),('trustedForeign',3,'login'),('splitTrusted',0,'configuration'),('badbeat',4,'heartbeat'),('lifecycle',5,'confirmed')]
    diff=[('badinit',1,'invalid_negotiation'),('badprefix',2,'invalid_update'),('shortfield',2,'invalid_update'),
          ('closed',5,'unconfirmed'),('empty',5,'unconfirmed')]
    mode=sys.argv[1:]
    if mode==['--diff']:cases=[c for c in original if c[0] in ('switch','loop','login200','unknown')]+diff
    elif mode==['--baseline']:cases=diff
    elif mode==['--tea']:cases=[('tea',5,'confirmed'),('teaUpdate',6,'confirmed')]
    elif mode==['--route']:cases=[('route',5,'confirmed'),('routeForeign',0,'configuration')]
    elif not mode:cases=original+diff
    else:raise ValueError('unknown test mode')
    for scenario,total,final in cases:
        paths=[]; errors=[]
        algo=windows if scenario=='windows' else legacy
        if scenario=='tea':algo=tea
        first,second,iv=keys[3:] if scenario=='windows' else keys[:3]
        cfg=dict(TrustedOrigins=[origin],TicketUrl=origin+'/ticket',LoginUrl=origin+'/login',User='demo<&',Password='fiction<&>pass',IP='192.0.2.3',Gateway='192.0.2.1',Mac='mock')
        if scenario in ['downgrade','refresh','route','routeForeign']:
            del cfg['TicketUrl'],cfg['LoginUrl']
            cfg['PortalUrl']=origin+'/index.cgi'
        if scenario=='pinnedSelfSigned':cfg['CertificateSha256']={origin:hashlib.sha256(t.joinpath('cert.der').read_bytes()).hexdigest()}
        if scenario=='missingPin':cfg['CertificateSha256']={}
        if scenario in ['trustedForeign','splitTrusted','routeForeign']:cfg['TrustedOrigins'].append('https://other.invalid')
        if scenario=='splitTrusted':cfg['LoginUrl']='https://other.invalid/login'
        if scenario=='http':cfg['LoginUrl']=cfg['LoginUrl'].replace('https:', 'http:')
        cmd=[str(Path('Moonlight-I.exe').resolve())] if scenario in ['untrusted','http','pinnedSelfSigned','missingPin'] else [runner,der]
        result=sp.run(cmd,input=json.dumps(cfg)+'\n{"action":"check"}\n{"action":"stop"}\n',text=True,capture_output=True,timeout=25)
        events=[json.loads(line) for line in result.stdout.splitlines()]
        if mode==['--baseline']:
            assert not errors and events
            print('OBSERVED',scenario,'requests',len(paths),'login',paths.count('/login'),'logout',paths.count('/logout'),events[-1])
            continue
        assert not errors and len(paths)==total and events and events[-1]['message']==final,(scenario,errors,paths,events)
        assert 'fiction' not in result.stdout+result.stderr and 'fake' not in result.stdout+result.stderr
        if scenario in ['lifecycle','refresh','windows','switch','route','tea','teaUpdate']:
            assert [e['type'] for e in events]==['online','schedule','heartbeat','schedule','stopped']
            assert events[1]['message']=='60' and events[3]['message']=='45' and result.returncode==0
        elif scenario in ['closed','empty']:
            assert paths.count('/logout')==1 and events[-1]['type']=='stopped' and result.returncode==0
        else:
            assert result.returncode==1
            if scenario in ('badinit','badprefix','shortfield'):assert '/login' not in paths
        print('PASS',scenario,'requests',len(paths))
    srv.shutdown();srv.server_close()

