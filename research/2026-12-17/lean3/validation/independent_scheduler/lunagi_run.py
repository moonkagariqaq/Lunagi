"""Identical 120 second public-path/one transient heartbeat scenarios for the Go owner."""
from pathlib import Path
import shutil,os,tempfile,subprocess,sys
go=r'''package main
import("testing";"testing/synctest";"time";"esurfing/network")
func TestShortPolicyReplay(t *testing.T){
 for _,tc:=range []struct{name string;owned,firstFail bool}{{"external-public",false,false},{"owned-one-transient",true,true},{"owned-healthy",true,false}}{t.Run(tc.name,func(t *testing.T){synctest.Test(t,func(t *testing.T){
 l:=&simulated{external:!tc.owned,delay:20*time.Second};l.onBeat=func(n int)(time.Duration,error){if tc.firstFail && n==1{return 0,&network.AuthResponseError{Reason:"timeout"}};return l.delay,nil}
 r:=run(t,newMemory(),l,true);p,auth:=l.probes,l.submits;r.state() // order initial counter snapshot before future worker launches
 // Both simulations end just before t=120s; the upstream loop's IsRunning
 // also excludes events at exactly that endpoint.
 advanceClock(120*time.Second-time.Nanosecond)
 snap:=r.state()
 t.Logf("owned_after=%t heartbeat_attempts=%d subsequent_egress_rounds=%d new_login_calls=%d state=%s",r.e.owned,len(l.beat),l.probes-p,l.submits-auth,snap.State)
 if r.e.owned!=tc.owned || l.submits!=auth || tc.firstFail&&len(l.beat)<2{t.Fatal("lease lost or resubmitted")}})})}}
'''
for src in sys.argv[1:]:
 print('core',src,flush=True)
 with tempfile.TemporaryDirectory() as tmp:
  dst=Path(tmp)/'core';shutil.copytree(src,dst);(dst/'comparison_clock_test.go').write_text(go)
  subprocess.run(['go','test','-race','-count=1','-run','^TestShortPolicyReplay$','-v','.'],cwd=dst,env=dict(os.environ,GOPROXY='off',GOTOOLCHAIN='local'),check=True)
