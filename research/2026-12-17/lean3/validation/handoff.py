"""Compile actual first-install orchestration with in-memory OS doubles.
Python 3.9+, dotnet SDK 8. No UAC, SCM, files outside temporary directory,
network, credentials or Windows API exercised. Not a substitute for Windows."""
import pathlib as pl, subprocess as sp, tempfile, shutil, sys, json
P=pl.Path
source=(P(__file__).resolve().parents[1]/'source/CampusLink.cs').read_text(encoding='utf-8-sig')
def between(start,end):
    a=source.index(start)
    return source[a:source.index(end,a)]
gui=between('    internal static bool InstallFromUI','    static void SelfTest')
admin=between('    static Settings Portable','    static void Cleanup')
# Replace only the process wait handle binding with the process double.
handle='exited.SafeWaitHandle=new Microsoft.Win32.SafeHandles.SafeWaitHandle(helper.Handle,false);'
assert handle in gui
gui=gui.replace(handle,'exited.Event=helper.Exit;')
code=r'''
using System;
using System.IO;
using System.Text;
using System.ComponentModel;
using System.Diagnostics;
using System.Reflection;
using System.Threading;
using System.Threading.Tasks;
using static Test;
class Test {
 public static string mode, rev=Guid.NewGuid().ToString("D");
 public static volatile bool local,registered,ready,retired,resumed,unsafeOrder;
 public static volatile int reads;
 public static ManualResetEventSlim staged,release;
 public static void Assert(bool ok){if(!ok)throw new Exception("failure: "+mode);}
 public static void Main(){
    foreach(var m in new[]{"success","cancel","staging","ready","create","retire","denied","changed","stop","no-resume","unknown-scm","pending"}){
      mode=m;local=true;registered=ready=retired=resumed=unsafeOrder=false;reads=0;
      staged=new ManualResetEventSlim();release=new ManualResetEventSlim();
      bool ok=App.InstallFromUI(new Settings());
      Assert(!unsafeOrder && ok==(m=="success"||m=="pending"));
      if(ok) Assert(!local && registered && ready && retired && !resumed && reads==2);
      else {
        Assert(!retired && !registered);
        Assert(resumed==(m=="ready"||m=="create"||m=="retire"));
        Assert(local==(resumed||m=="cancel"||m=="staging"||m=="stop"));
      }
      Console.WriteLine("PASS "+m);
    }
 }
}
class Settings {
 public string AccountVersion=rev,User="x",Password="x",OwnerSid="fake";
 public bool Remember=true,Automatic,Rejected,ManualStop=false;
 public long PendingUntil;
}
class App{
 public const string ServiceName="mock",Bin="mock",Data="mock",Root="mock";
 public static void EnsureOldStopped(bool b){}
 public static void ExtractCore(string s){if(!local)unsafeOrder=true;if(mode=="staging")throw new IOException();}
 public static string Signal(Guid id,string phase)=>phase;
 static EventWaitHandle CreateSignal(Guid id,string p)=>new EventWaitHandle(p);
''' + gui + r'''
}
class Installer{
 static void RequireAdministrator(){}
 static void SecureDirectory(string a,string b,bool c){}
 static void Recovery(string args){}
 static void Cleanup(){}
 const string Owner="mock",Executable="mock";
''' +admin+r'''
}
class WaitHandle:IDisposable {
 public ManualResetEventSlim Event;
 public static int WaitAny(WaitHandle[] a)=>System.Threading.WaitHandle.WaitAny(new[]{a[0].Event.WaitHandle,a[1].Event.WaitHandle},5000);
 public bool WaitOne(int n)=>Event.Wait(1000);
 public void Set()=>Event.Set();
 public void Dispose(){}
}
enum EventWaitHandleRights{Modify,Synchronize}
class EventWaitHandle:WaitHandle {
 public EventWaitHandle(string p){Event=p=="prepared"?staged:release;}
 public static EventWaitHandle OpenExisting(string p,EventWaitHandleRights r)=>new EventWaitHandle(p);
}
class ManualResetEvent:WaitHandle{public ManualResetEvent(bool b){}}
class Process:IDisposable{
 public ManualResetEventSlim Exit=new ManualResetEventSlim(); public int ExitCode=1; Task t;
 public static Process Start(ProcessStartInfo info){
    if(mode=="cancel")throw new Win32Exception();
    var p=new Process(); var args=info.Arguments.Split(' ');
    p.t=Task.Run(()=>{try{Installer.Install(args[1],Guid.ParseExact(args[2],"N"));p.ExitCode=0;}catch{}finally{p.Exit.Set();}});
    return p;
 }
 public void WaitForExit()=>t.Wait();
 public void Dispose()=>WaitForExit();
}
class ControlClient{
 public static bool HasLocal=>local;
 public bool Desired=>mode!="no-resume";
 public static ControlClient Send(string a,Settings s=null){
    if(a=="connect"){if(registered||local||retired||mode=="unknown-scm")unsafeOrder=true;resumed=local=true;}
    return new ControlClient();
 }
 public static void StopLocal(){if(!staged.IsSet||registered)unsafeOrder=true;if(mode=="stop")throw new IOException();local=false;}
}
class Native {
 public static bool ServiceAbsent()=>!registered&&!(mode=="unknown-scm" && !local);
 public static void Install(string s){if(local||!release.IsSet)unsafeOrder=true;if(mode=="create")throw new IOException();registered=true;}
 public static void Remove()=>registered=false;
}
class Store {
 public static Settings Read(bool b){
    ++reads;
    return new Settings{Rejected=mode=="denied"&&!local,AccountVersion=mode=="changed"&&!local?"new":rev,PendingUntil=mode=="pending"&&!local?100:0};
 }
 public static void Bootstrap(Settings s){if(local||!release.IsSet||!s.Automatic||mode=="pending"&&s.PendingUntil!=100)unsafeOrder=true;}
 public static void RetirePortable(string v){if(!ready||!registered||local)unsafeOrder=true;if(mode=="retire")throw new IOException();retired=true;}
}
class Journal{public static string Folder(bool b)=>"mock";}
class File{public static void WriteAllText(string a,string b,Encoding c){}}
class ServiceController:IDisposable{
 public ServiceController(string s){}
 public void Start(string[] a){if(local||!registered||a[0]!="await-ui")unsafeOrder=true;}
 public void Dispose(){}
}
class Updater {
 public static void WaitReady(ServiceController s,bool match){if(mode=="ready"||mode=="no-resume")throw new IOException();ready=true;}
 public static void Stop(ServiceController s)=>ready=false;
}
'''
dot=P(sys.argv[1] if len(sys.argv)>1 else shutil.which('dotnet')).resolve()
sdk=sorted((dot.parent/'sdk').glob('8.*'))[-1]
refs=sorted((dot.parent/'packs/Microsoft.NETCore.App.Ref').glob('8.*'))[-1]/'ref/net8.0'
with tempfile.TemporaryDirectory() as d:
    wd=P(d)
    (wd/'Test.cs').write_text(code,encoding='utf-8')
    sp.run([dot,sdk/'Roslyn/bincore/csc.dll','/nologo','/target:exe','/out:Test.dll',*('/r:'+str(p) for p in refs.glob('*.dll')),'Test.cs'],cwd=wd,check=True)
    (wd/'Test.runtimeconfig.json').write_text(json.dumps(dict(runtimeOptions=dict(tfm='net8.0',framework=dict(name='Microsoft.NETCore.App',version='8.0.0')))))
    sp.run([dot,'Test.dll'],check=True,cwd=wd,timeout=30)
