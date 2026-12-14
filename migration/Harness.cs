using System;
using System.IO;
using System.Threading;
using System.Diagnostics;
using System.Linq;
internal static class Migration {
    static string root;
    static string PathFor(string f){return Path.Combine(root,f);}
    internal static Adapter Pick(Settings s){
        return new Adapter{Name="模拟网卡",IP="192.0.2.4",DNS="192.0.2.53",Gateway="192.0.2.1"};
    }
    static void Wait(Func<bool> ok,int seconds,string message){
        var watch=Stopwatch.StartNew();
        while(!ok()){
            if(watch.Elapsed.TotalSeconds>seconds)throw new Exception(message);
            Thread.Sleep(20);
        }
    }
    static void Require(bool ok,string msg){if(!ok)throw new Exception(msg);}
    static void Flag(string name){File.WriteAllText(PathFor(name),"1");}
    static int Main(string[] args){
        string mode=args[0];
        root=Path.Combine(Path.GetTempPath(),"mr-"+Guid.NewGuid());
        Directory.CreateDirectory(root);
        Environment.SetEnvironmentVariable("MR_FIXTURE",root);
        try {
            using(var engine=new AuthEngine(false,root,a=>"")){
                var s=new Settings{User="演示",Password="模拟<&",Portal="https://portal.invalid/",Network="模拟网卡",Smart=false,AutoPortalIP=false,Remember=false};
                if(mode=="reject"||mode=="external")Flag(mode);
                engine.Start();engine.Connect(s);
                if(mode=="reject"){
                    Wait(()=>engine.Read().State=="rejected"&&!engine.Read().Desired,6,"reject not terminal");
                    Require(engine.Read().LoginAttempts==1,"duplicate login");
                    Console.WriteLine("PASS rejected, desired=false, attempts=1");return 0;
                }
                if(mode=="external"){
                    Wait(()=>engine.Read().State=="external",5,"missing external");
                    Require(engine.Read().LoginAttempts==0,"login while external");
                    File.Delete(PathFor(mode));engine.Check();
                }
                Wait(()=>engine.Read().State=="online",7,"no online: "+mode);
                Thread.Sleep(400);
                var sw=Stopwatch.StartNew();
                if(mode=="external"){
                    Require(engine.Read().CoreStarts==1 && engine.Read().LoginAttempts==1,"external restart");
                    engine.Disconnect();Wait(()=>!engine.Read().Running,5,"external stop");
                    Console.WriteLine("PASS external -> check -> login, same process");return 0;
                }
                if(mode=="cancel"){
                    Flag("down");Wait(()=>engine.Read().State=="waiting",5,"waiting");
                    engine.Disconnect();Thread.Sleep(5500);
                    Require(!engine.Read().Running&&!engine.Read().Desired&&engine.Read().CoreStarts==1,"retry not cancelled");
                    Console.WriteLine("PASS manual cancellation during retry delay");return 0;
                }
                Flag(mode);
                if(mode=="hint"){
                    Wait(()=>engine.Read().Heartbeat!=0,5,"no early heartbeat");
                    long beat=engine.Read().Heartbeat;
                    engine.Check();
                    Wait(()=>engine.Read().Heartbeat>beat,3,"check lost");
                    Require(engine.Read().CoreStarts==1&&engine.Read().LoginAttempts==1,"unnecessary restart");
                    engine.Disconnect();
                    Wait(()=>!engine.Read().Running,4,"stop");
                    Require(engine.Read().State=="idle","stale result");
                }else{
                    if(mode!="down")Wait(()=>engine.Read().State=="checking",mode=="freeze"?23:5,"no checking");
                    long observed=sw.ElapsedMilliseconds;
                    Wait(()=>engine.Read().State=="waiting",mode=="wan"?19:8,"no waiting");
                    long waiting=sw.ElapsedMilliseconds;
                    File.Delete(PathFor(mode));
                    Wait(()=>engine.Read().State=="online"&&engine.Read().Restarts==1,10,"recovery");
                    Require(engine.Read().LoginAttempts==2,"wrong login count");
                    engine.Disconnect();
                    Wait(()=>!engine.Read().Running,5,"stop");
                    Console.Write("signal_ms="+(mode=="down"?waiting:observed)+" waiting_ms="+waiting+" ");
                }
                string[] trace=File.ReadAllLines(PathFor("events"));
                int count=trace.Count(e=>e=="heartbeat");
                Require(trace.Count(e=>e=="login")==engine.Read().LoginAttempts,"counter divergence");
                Require(count==(mode=="wan"||mode=="hint"?2:0),"unexpected heartbeat count");
                Console.WriteLine("PASS "+mode+" total_ms="+sw.ElapsedMilliseconds+" starts="+engine.Read().CoreStarts+" beats="+count+" logout="+trace.Count(e=>e=="logout"));
            }
            return 0;
        }catch(Exception e){Console.Error.WriteLine(mode+" "+e.Message);return 1;}
    }
}
