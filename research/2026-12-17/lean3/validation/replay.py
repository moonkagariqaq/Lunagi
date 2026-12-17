#!/usr/bin/env python3
"""Replay one healthy virtual day in disposable copies. Pass a path to the
RC16 EsurfingGo directory, and optionally the new EsurfingGo directory.
Requirements: Python 3.9+ and Go 1.25.5+ with the modules already cached.
Only the injected test is run. No campus requests, credentials or Windows API.
Results describe allocation traffic, not resident memory or actual CPU usage.
"""
import os, pathlib, re, shutil, statistics, subprocess, sys, tempfile
P=pathlib.Path
header='''package main
import("context";"runtime";"testing";"testing/synctest";"time")
func TestSingleSchedulerReplay(t *testing.T){
 synctest.Test(t,func(t *testing.T){
  ctx,cancel:=context.WithCancel(t.Context());defer cancel()
  time.AfterFunc(24*time.Hour+time.Millisecond,cancel)
  var initial,final runtime.MemStats
  var beats,probes int
  runtime.GC();runtime.ReadMemStats(&initial)
'''
old='''  err:=runSession(ctx,nil,true,true,func()bool{return true},func()time.Duration{return 180*time.Second},
   func()error{beats++;return nil},func(time.Duration)time.Duration{return 12*time.Second},
   func(context.Context,bool,bool)(bool,bool){probes++;return true,false},func(bool,bool)error{return nil})
  if err!=nil{t.Fatal(err)}
'''
new='''  l:=&simulated{delay:180*time.Second}
  e,err:=newEngine(quietRepo{newMemory()},l.open,true,true,false)
  if err!=nil{t.Fatal(err)}
  e.loop(ctx,nil)
  beats,probes=len(l.beat),l.probes
'''
tail='''  runtime.ReadMemStats(&final)
  t.Logf("SAMPLE beats=%d probes=%d bytes=%d allocations=%d",beats,probes,final.TotalAlloc-initial.TotalAlloc,final.Mallocs-initial.Mallocs)
  if beats!=480||probes!=7201{t.Fatal("unexpected cadence")}
 })
}
'''
extra='''type quietRepo struct{*memoryRepo}
func(quietRepo)log(string){}
'''
def replay(label,location,body):
    with tempfile.TemporaryDirectory(prefix='lunagi-replay-') as tmp:
        wd=P(tmp)/'copy'
        shutil.copytree(location,wd,ignore=shutil.ignore_patterns('.git','*.exe'))
        (wd/'single_scheduler_replay_test.go').write_text(header+body+tail+(extra if label=="Single" else ""),encoding='utf-8')
        cmd=['go','test','-mod=readonly','-run','^TestSingleSchedulerReplay$','-count=5','-v','.']
        proc=subprocess.run(cmd,cwd=wd,env=dict(os.environ,GOMAXPROCS="1",GOPROXY="off",GOTOOLCHAIN="local"),stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True)
        if proc.returncode:
            print(proc.stdout);proc.check_returncode()
        values=re.findall(r'SAMPLE beats=(\d+) probes=(\d+) bytes=(\d+) allocations=(\d+)',proc.stdout)
        if len(values)!=5:raise RuntimeError("missing measurements")
        print(label,"median of 5:",dict(zip(["beats","probes","allocated_bytes","allocations"],[statistics.median(map(int,col)) for col in zip(*values)])))
if __name__=="__main__":
    if len(sys.argv) not in (2,3):sys.exit("python replay.py PATH_TO_RC16_ESURFINGGO [PATH_TO_SINGLE_ESURFINGGO]")
    print(subprocess.check_output(['go','version'],text=True).strip())
    replay('RC16',P(sys.argv[1]),old)
    replay('Single',P(sys.argv[2]) if len(sys.argv)==3 else P(__file__).resolve().parents[1]/'source'/'EsurfingGo',new)

