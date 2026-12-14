using System;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading;
using System.Web.Script.Serialization;

internal enum Link { Unknown, Up, Down, InternetLost }
internal interface ICore {
    int Seconds {get;}
    void Login(Action attempt);
    void Heartbeat();
    bool Logout();
    Link Sample();
}
internal class HostInput {
    public string Action {get;set;}
    public string User {get;set;}
    public string Password {get;set;}
    public string Interface {get;set;}
    public string Dns {get;set;}
    public string Portal {get;set;}
    public bool Direct {get;set;}
    public bool AutoPortalIP {get;set;}
    public string[] TrustedOrigins {get;set;}
}
internal sealed class HostLoop {
    readonly AutoResetEvent wake=new AutoResetEvent(false);
    readonly Stopwatch timer=Stopwatch.StartNew();
    volatile bool stop;
    long sequence;
    static readonly JavaScriptSerializer output=new JavaScriptSerializer();
    static void Emit(string kind,string message) {
        Console.WriteLine(output.Serialize(new {type=kind,message=message,time=DateTime.Now.ToString("HH:mm:ss")}));
        Console.Out.Flush();
    }
    void Progress(string type){Emit(type,(++sequence).ToString());}
    void Commands(){
        var parser=new JavaScriptSerializer{MaxJsonLength=16384,RecursionLimit=4};
        try {
            string line;
            while((line=Console.ReadLine())!=null){
                try {
                    var cmd=parser.Deserialize<HostInput>(line);
                    if(cmd==null) continue;
                    if(cmd.Action=="stop") break;
                    if(cmd.Action=="check") wake.Set();
                } catch(ArgumentException){} catch(InvalidOperationException){}
            }
        } catch(IOException){} finally {stop=true;wake.Set();}
    }
    void Maintain(ICore core){
        long due=timer.ElapsedMilliseconds+core.Seconds*1000L;
        long pulse=0,sample=0,lastHint=-60000;
        int down=0,loss=0;
        bool seenUp=false,confirmedOnce=false,force=false;
        while(!stop) {
            long now=timer.ElapsedMilliseconds;
            if(now>=pulse){Progress("idle");pulse=now+6000;}
            if(now>=sample) {
                sample=now+1000;
                Link link=core.Sample();
                down=link==Link.Down?down+1:0;
                if(down>=2){Emit("reconnecting","所选网卡连接已断开");return;}
                if(link==Link.Up) seenUp=true;
                loss=link==Link.InternetLost?loss+1:0;
                if(seenUp && loss>=2 && now-lastHint>=60000 && !confirmedOnce) {
                    seenUp=false;lastHint=now;force=true;
                    Emit("checking","网络可达性变化，正在复查校园会话");
                }
            }
            if(force||now>=due) {
                if(stop) break;
                force=false;
                Progress("busy");
                try {
                    core.Heartbeat();
                    if(stop) break;
                    confirmedOnce=false;
                    Emit("heartbeat","心跳成功");
                    Emit("schedule",core.Seconds.ToString());
                    due=timer.ElapsedMilliseconds+core.Seconds*1000L;
                } catch(Exception) {
                    if(stop) break;
                    if(confirmedOnce){Emit("reconnecting","连续两次心跳失败");return;}
                    confirmedOnce=true;
                    Emit("checking","校园网暂未响应，15 秒后复查");
                    due=timer.ElapsedMilliseconds+15000;
                }
                pulse=0;
                continue;
            }
            int wait=(int)Math.Max(0,Math.Min(due,Math.Min(sample,pulse))-timer.ElapsedMilliseconds);
            force=wake.WaitOne(wait);
        }
    }
    internal int Run(Func<HostInput,Func<bool>,ICore> factory) {
        Console.InputEncoding=new UTF8Encoding(false);
        Console.OutputEncoding=new UTF8Encoding(false);
        HostInput start=null;
        try {
            var parser=new JavaScriptSerializer{MaxJsonLength=65536,RecursionLimit=4};
            start=parser.Deserialize<HostInput>(Console.ReadLine());
            if(start==null||start.Action!="start"||String.IsNullOrWhiteSpace(start.Interface)||
                String.IsNullOrWhiteSpace(start.User)||String.IsNullOrEmpty(start.Password))
                throw new InvalidDataException();
            new Thread(Commands){IsBackground=true}.Start();
            Emit("status","正在准备校园认证");
            ICore core;
            while(true) {
                if(stop)return 0;
                try {core=factory(start,()=>stop);break;}
                catch(ExternalNetwork) {
                    Emit("external","网络已通，本机未认证");
                    Emit("schedule","10");
                    wake.WaitOne(10000);
                }
            }
            if(stop) return 0;
            core.Login(()=>{if(stop)throw new OperationCanceledException();Emit("login_attempt","1");});
            start.Password=start.User=null;
            try {
                if(!stop) {
                    Emit("online","认证成功");Emit("schedule",core.Seconds.ToString());
                    Maintain(core);
                }
            } finally {
                Progress("busy");
                bool ok=false;
                try {ok=core.Logout();}catch(Exception){}
                Emit("stopped",ok?"confirmed":"unconfirmed");
            }
            return 0;
        } catch(LoginDenied) {Emit("rejected","登录被拒绝");return 1;}
          catch(Exception) {if(!stop)Emit("error","认证条件未满足或网络不可用");return stop?0:1;}
        finally {if(start!=null)start.Password=start.User=null;}
    }
}
internal sealed class ExternalNetwork : Exception {}
internal sealed class LoginDenied : Exception {}
