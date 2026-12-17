"""Two independent lanes in the actual owner scheduler, in-memory campus.
The anonymous exit reader is delayed for 400 ms even after cancellation.
We drain it before closing/changing the session in both trees."""
from pathlib import Path
import tempfile,shutil,subprocess,os,sys
source=r'''package main
import("context";"testing";"testing/synctest";"time")
func TestDisconnectIndependentOfAnonymousRead(t *testing.T){synctest.Test(t,func(t *testing.T){
 l:=&simulated{delay:180*time.Second};r:=run(t,newMemory(),l,true)
 an:=time.Time{};begin:=time.Time{}
 l.onProbe=func(ctx context.Context,n int) observation{an=time.Now();<-ctx.Done();time.Sleep(400*time.Millisecond);return observation{online:true}}
 l.onEnd=func(context.Context)logoutReport{begin=time.Now();time.Sleep(54*time.Millisecond);return logoutReport{ack:acknowledged}}
 r.send(request{Action:"check"})
 if an.IsZero(){t.Fatal("fixture has no in-flight anonymous observation")}
 r.send(request{Action:"disconnect"})
 advanceClock(54*time.Millisecond);early:=r.state()
 if early.Desired||!early.Running{t.Fatal("retired scope before join / replay",early)}
 advanceClock(400*time.Millisecond);late:=r.state()
 if l.ended!=1||l.closed!=1||late.State!="idle"||late.Message!=string(acknowledged){t.Fatal(late,l.closed,l.ended)}
 t.Logf("logout begin latency=%v confirmed at 54ms=%t, after both lanes close: closed=%d submits=%d",begin.Sub(an),early.Message==string(acknowledged),l.closed,l.submits)
 if begin.Sub(an)!=EXPECT {t.Fatal("unexpected owner ordering")}
})}'''
def run(path):
 with tempfile.TemporaryDirectory() as tmp:
  core=Path(tmp)/'src';shutil.copytree(path,core)
  s=(core/'engine.go').read_text()
  independent='not before End.' in s
  (core/'lean_pending_read_test.go').write_text(source.replace('EXPECT','0' if independent else '400*time.Millisecond'))
  subprocess.run(['go','test','-race','-count=1','-run','^TestDisconnectIndependentOfAnonymousRead$','-v','.'],cwd=core,env=dict(os.environ,GOPROXY='off'),check=True)
if __name__=='__main__':
 for src in sys.argv[1:]:print('core',src,flush=True);run(src)
