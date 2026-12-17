"""Run actual desktop WAN command wrapper against a local no-network process in SDK 8.
No SCM, router, network traffic, elevated rights, Windows kernel or credentials.
"""
import pathlib as pl, subprocess as sp, tempfile, os, sys, shutil
P=pl.Path
dot=P(sys.argv[1] if len(sys.argv)>1 else shutil.which('dotnet')).resolve()
root=P(__file__).resolve().parents[1]
sdk=sorted((dot.parent/'sdk').glob('8.*'))[-1]
refs=sorted((dot.parent/'packs/Microsoft.NETCore.App.Ref').glob('8.*'))[-1]/'ref/net8.0'
with tempfile.TemporaryDirectory() as tmp:
 wd=P(tmp); os.chdir(wd)
 (wd/'helper').write_text('''#!/usr/bin/env python3
import os,sys,base64,time
assert sys.argv[1]=="--read-wan" and len(sys.argv)==3
s='' if sys.argv[2]=='-' else base64.b64decode(sys.argv[2],validate=True).decode()
if s=='timeout':time.sleep(11)
if s=='fail':sys.exit(2)
print({'':'192.0.2.3','中文 " / --service':'192.0.2.4'}[s])
''')
 (wd/'helper').chmod(0o700)
 (wd/'Test.cs').write_text((root/'source'/'Router.cs').read_text(encoding='utf-8-sig')+'''
internal static class ControlClient { public static string PortableCore(){return System.IO.Path.Combine(Environment.CurrentDirectory,"helper");}}
class Test {static void Main(){
 if(Router.Read("")!="192.0.2.3"||Router.Read("中文 \\" / --service")!="192.0.2.4"||Router.Read("fail")!="")throw new Exception("arguments or result");
 var t=Stopwatch.StartNew();
 if(Router.Read("timeout")!=""||t.Elapsed.TotalSeconds>10||t.Elapsed.TotalSeconds<6)throw new Exception("timeout");
 Console.WriteLine("PASS 4 developer-only calls: auto selection, Unicode/quoted adapter, bad exit, hung child; no real network");
}}''')
 sp.run([dot,sdk/'Roslyn/bincore/csc.dll','/nologo','/out:Test.dll',*('/r:'+str(p) for p in refs.glob('*.dll')),'Test.cs'],check=True)
 (wd/'Test.runtimeconfig.json').write_text('{"runtimeOptions":{"tfm":"net8.0","framework":{"name":"Microsoft.NETCore.App","version":"8.0.0"}}}')
 sp.run([dot,'Test.dll'],check=True,timeout=20)
