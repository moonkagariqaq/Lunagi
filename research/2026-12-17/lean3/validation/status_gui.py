"""Exercise actual WPF status routing with counted SCM, portable-start and IPC doubles."""
import pathlib as pl, subprocess as sp, tempfile, shutil, sys
P=pl.Path
dot=P(sys.argv[1] if len(sys.argv)>1 else shutil.which('dotnet')).resolve()
s=(P(__file__).resolve().parents[1]/'source'/'CampusLink.cs').read_text(encoding='utf-8-sig')
a=s.index('    internal static Snapshot ReadStatus')
body=s[a:s.index('    static Snapshot Exchange',a)]
code=r'''
using System;
class Snapshot {}
class Settings {public string AccountVersion;public bool Remember;}
class App { public static bool Installed{get{Test.scm++;return Test.registered;}} }
class Native {public static bool ServiceAbsent(){Test.absent++;return !Test.registered;} }
class Test {
 public static int scm,absent,starts,ipc;
 public static bool registered,HasLocal,failure;
 static object gate=new object();
 static Snapshot Exchange(bool machine,string action,Settings s,string token,int trace=0){
    ipc++;
    if(machine&&(!registered||failure))throw new InvalidOperationException();
    return new Snapshot();
 }
 static void StartLocal(){starts++;HasLocal=true;}
'''+body+r'''
 static void Reset(bool reg,bool portable){scm=absent=starts=ipc=0;registered=reg;HasLocal=portable;failure=false;}
 static void Eq(int x,int y){if(x!=y)throw new Exception(x+" != "+y);}
 static void Main(){
    Reset(true,false);
    for(int i=0;i<120;i++)ReadStatus(true,"same");
    Eq(scm,0);Eq(absent,0);Eq(ipc,120);Eq(starts,0);
    failure=true;try{ReadStatus(true,null);throw new Exception("masked");}catch(InvalidOperationException){}
    Eq(absent,1);Eq(starts,0);
    Reset(false,false);ReadStatus(true,null);Eq(absent,1);Eq(starts,0);
    Reset(false,true);ReadStatus(false,null);Eq(scm,1);Eq(starts,0);
    Send("disconnect");Eq(starts,0);Send("connect");Eq(starts,1);
    Reset(false,false);ReadStatus(false,null);Send("disconnect");Send("check");Eq(starts,0);Eq(ipc,0);
    Console.WriteLine("PASS 120 cached-service status requests, fault/removal, portable owner and absent-owner; read/stop never start auth");
 }
}'''
refs=sorted((dot.parent/'packs/Microsoft.NETCore.App.Ref').glob('8.*'))[-1]/'ref/net8.0'
sdk=sorted((dot.parent/'sdk').glob('8.*'))[-1]
with tempfile.TemporaryDirectory() as t:
 wd=P(t);(wd/'Test.cs').write_text(code)
 sp.run([dot,sdk/'Roslyn/bincore/csc.dll','/nologo','/out:Test.dll',*('/r:'+str(p) for p in refs.glob('*.dll')),'Test.cs'],cwd=wd,check=True)
 (wd/'Test.runtimeconfig.json').write_text('{"runtimeOptions":{"tfm":"net8.0","framework":{"name":"Microsoft.NETCore.App","version":"8.0.0"}}}')
 sp.run([dot,'Test.dll'],check=True,cwd=wd)
