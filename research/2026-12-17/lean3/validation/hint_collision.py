"""Place physical-interface and unicast-address notifications in their real actor
inboxes before scheduling it. No driver emulation; the OS snapshot function is
replaced with a test counter. The Windows acceptance gate remains separate."""
from pathlib import Path
import tempfile,shutil,subprocess,os,sys
fixture='''package main
import("context";"sync/atomic";"testing";"testing/synctest")
var physicalSamples atomic.Int32
func TestNativeBurstDoesNotHideMedia(t *testing.T){synctest.Test(t,func(t *testing.T){
 e,err:=newEngine(newMemory(),nil,false,false,true);if err!=nil{t.Fatal(err)}
 wake:=make(chan WAKE,1)
 ADDRESS
 MEDIA
 ctx,cancel:=context.WithCancel(context.Background());done:=make(chan struct{})
 go func(){defer close(done);e.loop(ctx,wake)}();synctest.Wait()
 cancel();<-done
 n:=physicalSamples.Load();t.Logf("other-address pending + physical selected-interface callback: media snapshots = %d",n)
 if n!=WANT{t.Fatal(n)}
})}'''
def run(path):
 with tempfile.TemporaryDirectory() as tmp:
  core=Path(tmp)/'src';shutil.copytree(path,core)
  p=core/'engine.go';s=p.read_text()
  shared='type interfaceHint struct' in s
  indexed='wake <-chan uint32' in s
  addr='select{case e.interfaceWake<-interfaceHint{321,true}:default:}' if shared else ('wake<-321' if indexed else 'wake<-struct{}{}')
  media='select{case e.interfaceWake<-interfaceHint{123,false}:default:}' if shared else 'select{case e.interfaceWake<-123:default:}'
  (core/'lean_burst_test.go').write_text(fixture.replace('WAKE','uint32' if indexed else 'struct{}').replace('ADDRESS',addr).replace('MEDIA',media).replace('WANT','0' if shared else '1'))
  stub=core/'diagnostic_nonwindows.go';s=stub.read_text();target='func sampleInterface(uint32) {}';assert target in s
  stub.write_text(s.replace(target,'func sampleInterface(index uint32){if index==123{physicalSamples.Add(1)}}'))
  subprocess.run(['go','test','-race','-count=1','-run','^TestNativeBurstDoesNotHideMedia$','-v','.'],cwd=core,env=dict(os.environ,GOPROXY='off'),check=True)
if __name__=='__main__':
 for src in sys.argv[1:]:print('core',src,flush=True);run(src)
