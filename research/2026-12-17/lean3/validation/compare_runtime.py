"""Compare actual scheduler behavior with a deterministic synthetic link. Uses
disposable copies only, keeps references to original source, no builds of or traffic
to either real campus or OS service manager. Requires Python, cached Go modules."""
from pathlib import Path
import sys,tempfile,shutil,os,subprocess,statistics,re,json
here=Path(__file__).resolve().parent
fixture=(here/'replay_fixture.go.txt').read_text().replace('import("runtime";','import("runtime";"sync/atomic";')
fixture += '''
var leanResetCounter,decisionCounter atomic.Uint64
func TestLeanStatusOnly(t *testing.T) {
 synctest.Test(t,func(t *testing.T){
  l:=&simulated{delay:180*time.Second}
  r:=run(t,newMemory(),l,true)
  before,decisions:=leanResetCounter.Load(),decisionCounter.Load()
  for range 100 { r.state() }
  t.Logf("status_reads=100 timer_resets=%d scheduling_rounds=%d opens=%d submits=%d probes=%d",leanResetCounter.Load()-before,decisionCounter.Load()-decisions,len(l.fresh),l.submits,l.probes)
  if len(l.fresh)!=1 || l.submits!=1 || l.probes!=1 {t.Fatal("status refresh initiated network I/O")}
 })
}
'''
def check(core):
    with tempfile.TemporaryDirectory() as d:
        copy=Path(d)/'src'
        shutil.copytree(core,copy)
        engine=copy/'engine.go'
        src=engine.read_text()
        marker='timer.Reset('
        assert src.count(marker)==1,'please review timer instrumentation'
        branch='d := e.advance()' if 'd := e.advance()' in src else 'e.advance()'
        if branch not in src: branch='e.drive()'
        assert src.count(branch)==1,branch
        engine.write_text(src.replace(branch,'decisionCounter.Add(1)\n '+branch).replace(marker,'leanResetCounter.Add(1)\n timer.Reset('))
        (copy/'lean_test.go').write_text(fixture)
        cmd=['go','test','-buildvcs=false','-mod=readonly','-count=7','-run','^TestLean(ActorReplayCost|StatusOnly)$','-v','.']
        result=subprocess.run(cmd,cwd=copy,env=dict(os.environ,GOMAXPROCS="1",GOPROXY="off",GOTOOLCHAIN="local"),capture_output=True,text=True)
        if result.returncode:
            print(result.stdout,result.stderr); result.check_returncode()
        vals=re.findall(r'opens=(\d+) logins=(\d+) beats=(\d+) probes=(\d+) bytes=(\d+) allocations=(\d+)',result.stdout)
        resets=re.findall(r'status_reads=100 timer_resets=(\d+)',result.stdout)
        assert len(vals)==len(resets)==7
        keys=['opens','logins','heartbeats','egress_rounds','allocated_bytes','allocations']
        r=dict(zip(keys,[statistics.median(map(int,col)) for col in zip(*vals)]))
        return dict(r, timer_resets_for_100_status_reads=statistics.median(map(int,resets)),scheduler_passes_for_100_status_reads=statistics.median(map(int,re.findall(r'scheduling_rounds=(\d+)',result.stdout))),runs=len(vals))
if __name__=='__main__':
    print(json.dumps({lbl:check(Path(path)) for lbl,path in zip(('baseline','candidate'),sys.argv[1:])},indent=2))
