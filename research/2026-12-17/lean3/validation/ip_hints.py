"""Script the row index supplied by Windows; no real events, network or secrets."""
from pathlib import Path
import tempfile,shutil,subprocess,os,sys
template=r'''package main
import("context";"fmt";"testing";"testing/synctest";"time")
func TestNativeAddressHintsScript(t *testing.T){synctest.Test(t,func(t *testing.T){
 l:=&simulated{delay:43*time.Second};m:=newMemory();e,err:=newEngine(m,l.open,true,true,false);if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());done:=make(chan struct{});wake:=make(chan HINT)
 go func(){defer close(done);e.loop(ctx,wake)}();defer func(){cancel();<-done}();synctest.Wait()
 signal:=func(idx uint32){SEND;synctest.Wait()}
 if e.snap.Since==0 {t.Fatal("no original confirmed session")}
 measure:=func(label string,idx uint32,n int) int{p:=l.probes;for range n{signal(idx)};v:=l.probes-p;t.Logf("%s: %d hints, %d new exit observations, total submissions=%d",label,n,v,l.submits);return v}
 a:=measure("other_interface",321,100);b:=measure("same_unchanged",123,100);c:=measure("system_resume",0,1)
 if a!=EXTRA||b!=EXTRA||c!=1||l.submits!=1{t.Fatal(fmt.Sprint(a,b,c,l.submits))}
 // Change the active binding. The next discovery reports only ordinary
 // public connectivity: cannot assert new ownership, submit or logout.
 previous:=len(l.fresh);l.onOpen=func(context.Context,int)error{l.external=true;return nil}; l.onBinding=func(bool)error{return errNewBinding};signal(123)
 t.Logf("binding changed: new discovery=%d, session owned=%t, logout=%d, total submissions=%d",len(l.fresh)-previous,e.owned,l.ended,l.submits)
 REBIND
 })}
'''
def run(path):
 with tempfile.TemporaryDirectory() as tmp:
  core=Path(tmp)/'src';shutil.copytree(path,core)
  indexed='wake <-chan uint32' in (core/'engine.go').read_text()
  s=(template.replace('HINT','uint32' if indexed else 'struct{}').replace('SEND','wake<-idx' if indexed else 'wake<-struct{}{}').replace('EXTRA','0' if indexed else '100')
    .replace('REBIND','if len(l.fresh)!=previous+1||e.owned||l.ended!=0||l.submits!=1{t.Fatal("unsafe binding change")}' if indexed else ''))
  (core/'lean_address_hint_test.go').write_text(s)
  subprocess.run(['go','test','-race','-count=1','-run','^TestNativeAddressHintsScript$','-v','.'],cwd=core,env=dict(os.environ,GOPROXY='off'),check=True)
if __name__=='__main__':
 for src in sys.argv[1:]:print('core',src,flush=True);run(src)
