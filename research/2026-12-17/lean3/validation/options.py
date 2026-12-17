"""Exercise actual Single 14 pure UI methods without Windows or a live service."""
import pathlib as pl, subprocess as sp, tempfile, shutil, sys, json
P=pl.Path
src=P(__file__).resolve().parents[1]/'source'
gui=(src/'Mobile.cs').read_text(encoding='utf-8-sig')
app=(src/'CampusLink.cs').read_text(encoding='utf-8-sig')
def part(s,begin,end):
    i=s.index(begin)
    return s[i:s.index(end,i)]
code='using System;\n'+part(app,'internal sealed class Settings','internal static class Store')+part(app,'internal sealed class Snapshot','internal static class ControlClient')
code+='class Test {\n'+part(gui,'    static string StatusText','    void Home()')+part(gui,'    static bool AccountOptions','    async void ApplyAccount')
code+=r'''
static void Check(bool ok){if(!ok)throw new Exception("UI policy mismatch");}
static void Main(){
 var bits=new[]{false,true};
 foreach(bool remember in bits) foreach(bool auto in bits) foreach(bool service in bits){
  var s=new Settings();
  bool prompt=AccountOptions(s,remember,auto,service);
  Check(s.Remember==remember&&s.Automatic==(remember&&auto&&service)&&prompt==(remember&&auto&&!service));
 }
 foreach(bool smart in bits) foreach(bool via in bits)
    {
    var s=new Settings{Smart=smart,AutoPortalIP=via}; Check(s.Router==(via&&!smart));
    s.Router=via;Check(s.Smart==!via&&s.AutoPortalIP==via);
 }
 string[,] cases={
 {"finishing","正在结束上次连接，随后重连","结束上次连接"},
 {"connecting","取票成功，正在登录","正在连接"},
 {"waiting","门户、协商或取票未完成 · 2 秒后重试","连接失败"},
 {"waiting","等待网络恢复 · 网卡或地址暂不可用","网络不可用"},
 {"waiting","无法确认是否需要登录，暂不提交","暂时无法判断网络状态"},
 {"waiting","登录结果未知，需复核门户","无法确认"},
 {"rejected","登录未通过，已暂停自动提交","账号和密码"},
 {"external","网络已通 · 本机未认证","网络已通"},
 {"idle","正在停止连接","未连接"},
 {"idle","已停止 · 无本机已确认会话","未连接"},
 {"idle","注销请求已获确认","未连接"},
 {"idle","注销未确认","未能确认"},
 {"error","后台暂时没有响应","没有响应"}};
 for(int i=0;i<cases.GetLength(0);i++){
    var snap=new Snapshot{State=cases[i,0],Message=cases[i,1]};
    if(snap.State=="idle")Check(!StatusText(snap,false).Contains("注销"));
    Check(StatusText(snap,false).Contains(cases[i,2])&&StatusText(snap,true)==cases[i,1]);
 }
 Console.WriteLine("PASS 8 startup/save combinations, 4 route combinations and 13 ordinary/developer messages");
}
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
