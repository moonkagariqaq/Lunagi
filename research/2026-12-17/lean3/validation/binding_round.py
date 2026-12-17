"""Count OS binding snapshots around *existing anonymous* HTTP observations.
No requests leave the process. OS state and HTTP204 are scripted. Actual
Probe/monitor/actor decision ordering are used, not elapsed network guesses."""
from pathlib import Path
import tempfile,shutil,subprocess,os,sys
template=r"""package main
import("context";"errors";"io";"net";"net/http";"strings";"testing";"sync";"net/url")
var alias=adapter{Name:"lean-fixture",Index:13,IP:"192.0.2.4",Gateway:"192.0.2.1"}
var changed bool
var count, calls int
var lock sync.Mutex
func dummyBinding()(adapter,error){lock.Lock();defer lock.Unlock(); count++;a:=alias;if changed{a.Gateway="192.0.2.99"};return a,nil}
func TestAnonBindingRounds(t *testing.T){
 for _,first:=range []bool{false,true}{for _,tc:=range []bool{false,true}{
  lock.Lock();changed=false;count,calls=0,0;lock.Unlock()
  hc:=&http.Client{Transport:fakeRoundTrip(func(*http.Request)(*http.Response,error){
    lock.Lock();calls++; changed=tc;lock.Unlock()
    return &http.Response{StatusCode:204,Header:http.Header{},Body:io.NopCloser(strings.NewReader(""))},nil
  })}
  base:=&http.Transport{DialContext:func(context.Context,string,string)(net.Conn,error){return nil,errors.New("fixture offline")}}
  entry,_:=url.Parse("http://192.0.2.20:7001/index.cgi")
  l:=&campus{nic:alias,selection:alias.Name,base:base,entry:entry, HTTPFIELDS}
  o:=l.Probe(t.Context(),first,false)
  lock.Lock();snapshot,requests:=count,calls;lock.Unlock()
  t.Logf("first=%t changed=%t eligible_online=%t binding_snapshots=%d anonymous_https_requests=%d",first,tc,o.online&&!o.changed&&!o.missing,snapshot,requests)
  if !tc && !o.online || tc && !o.changed {t.Fatal("lost binding guard",o)}
 }}
}
"""
def run(path):
 with tempfile.TemporaryDirectory() as tmp:
  core=Path(tmp)/'src';shutil.copytree(path,core)
  p=core/'iface_nonwindows.go';s=p.read_text();marker='func bindingFor(name string) (adapter, error) {'
  p.write_text(s.replace(marker,marker+'\n if name=="lean-fixture"{return dummyBinding()}'))
  q=core/'link.go';text=q.read_text()
  fields='main:hc,alt:hc' if 'l.main' in text else 'exit:hc'
  (core/'leanbinding_test.go').write_text(template.replace('HTTPFIELDS',fields).replace('o.online&&!o.changed&&!o.missing','o.online&&o.binding==nil' if 'binding error' in text or 'binding  error' in text or 'binding' in text.split('type observation struct {')[1].split('}')[0] else 'o.online&&!o.changed&&!o.missing').replace('tc && !o.changed','tc && (o.binding!=errNewBinding || o.online)' if 'binding' in text.split('type observation struct {')[1].split('}')[0] else 'tc && !o.changed'))
  subprocess.run(['go','test','-race','-count=1','-run','^TestAnonBindingRounds$','-v','.'],cwd=core,env=dict(os.environ,GOPROXY='off'),check=True)
if __name__=='__main__':
 for p in sys.argv[1:]:print('core',p,flush=True);run(p)
