using System;
using System.Diagnostics;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
class Endurance {
    static string root;
    static volatile string scenario="startup",gateway="1";
    static volatile bool done;
    static int errors,cycles;
    static long active;
    static Stopwatch t=Stopwatch.StartNew();
    static AuthEngine engine;
    static readonly object sync=new object();
    static void Log(string msg){
        lock(sync)File.AppendAllText(Path.Combine(root,"events.csv"),DateTime.UtcNow.ToString("o")+","+t.ElapsedMilliseconds+","+scenario+","+msg+"\n");
    }
    internal static Adapter Pick(Settings s){
        string g=gateway;
        return g=="off"?null:new Adapter{Name="mock",IP="192.0.2.2",DNS="192.0.2.3",Gateway=g};
    }
    static string Metrics(Process p){
        p.Refresh();
        return p.Id+","+p.PrivateMemorySize64+","+p.WorkingSet64+","+p.HandleCount+","+p.Threads.Count+","+(long)p.TotalProcessorTime.TotalMilliseconds;
    }
    static void Sample(){
        long last=t.ElapsedMilliseconds;
        using(var self=Process.GetCurrentProcess()){
            while(!done){
                long now=t.ElapsedMilliseconds,delta=now-last;last=now;
                if(delta<15000)Interlocked.Add(ref active,delta);else Log("gap,"+delta);
                try{
                    string child=",,,,,";
                    try{
                        int id=int.Parse(File.ReadAllText(Path.Combine(root,"child.pid")));
                        using(var c=Process.GetProcessById(id)){
                            if(c.ProcessName=="campus-core"&&c.MainModule.FileName.StartsWith(root,StringComparison.OrdinalIgnoreCase))child=Metrics(c);
                        }
                    }catch{}
                    var snap=engine.Read();
                    File.AppendAllText(Path.Combine(root,"metrics.csv"),DateTime.UtcNow.ToString("o")+","+now+","+Interlocked.Read(ref active)+","+scenario+","+snap.State+","+cycles+","+errors+","+Metrics(self)+","+child+"\n");
                }catch(Exception e){Interlocked.Increment(ref errors);Log("sample_error,"+e.GetType().Name);}
                Thread.Sleep(5000);
            }
        }
    }
    static void Wait(Func<Snapshot,bool> condition,int seconds){
        var sw=Stopwatch.StartNew();
        while(!condition(engine.Read())){
            if(sw.Elapsed.TotalSeconds>seconds)throw new TimeoutException();
            Thread.Sleep(50);
        }
    }
    static void Stop(){
        engine.Disconnect();Wait(s=>!s.Running&&!s.Desired&&s.State=="idle",32);
    }
    static Settings Config(string name){return new Settings{User=name,Password="dummy",Automatic=false};}
    static void Online(){Wait(s=>s.Running&&s.State=="online",12);}
    static void Case(string name){
        scenario=name;gateway="1";Stop();
        File.Delete(Path.Combine(root,"once"));
        long start=t.ElapsedMilliseconds;
        Log("begin,0");
        engine.Connect(Config(name));
        if(name=="reject-once"){
            Wait(s=>!s.Desired&&s.State=="rejected",10);
            Thread.Sleep(6000);
            if(engine.Read().Desired||engine.Read().Running)throw new Exception("reject retry");
        }else{
            Online();
            if(name=="silent-once"){
                Wait(s=>s.State=="checking",340);Log("checking,"+(t.ElapsedMilliseconds-start));
                Wait(s=>s.State=="online"&&s.Recoveries>0,135);
            }else if(name=="resume"){
                long old=engine.Read().Heartbeat;start=t.ElapsedMilliseconds;engine.Check();
                Wait(s=>s.Heartbeat>old,10);
            }else if(name=="switch"){
                int count=engine.Read().Recoveries;start=t.ElapsedMilliseconds;gateway="2";
                Wait(s=>s.State=="online"&&s.Recoveries>count,18);
            }else if(name=="offline"){
                gateway="off";Wait(s=>!s.Running&&s.State=="waiting",14);
                start=t.ElapsedMilliseconds;gateway="1";Online();
            }else if(name=="concurrent"){
                Parallel.For(0,100,i=>{if(i%3==0)engine.Check();else engine.Connect(Config(name));});
                Stop();Thread.Sleep(1500);
                if(engine.Read().Running||engine.Read().Desired)throw new Exception("late restart");
            }
        }
        Log("pass,"+(t.ElapsedMilliseconds-start));cycles++;
    }
    static int Main(string[] args){
        root=args[0];Environment.SetEnvironmentVariable("MOON_RUN",root);
        Environment.SetEnvironmentVariable("TEMP",root);Environment.SetEnvironmentVariable("TMP",root);
        File.WriteAllText(Path.Combine(root,"events.csv"),"utc,ms,case,event,value\n");
        File.WriteAllText(Path.Combine(root,"metrics.csv"),"utc,elapsed_ms,active_ms,case,state,passes,errors,pid,private,working,handles,threads,cpu_ms,child_pid,child_private,child_working,child_handles,child_threads,child_cpu_ms\n");
        try{
            long clock=0;
            var deadline=new ProgressDeadline(()=>clock);
            deadline.Observe("schedule","180");
            clock=299;if(deadline.Poll()!=null)throw new Exception("early");
            clock=300;if(deadline.Poll()!="check")throw new Exception("probe");
            clock=390;if(deadline.Poll()!="restart")throw new Exception("deadline");
            Log("simulated_deadline,390");
            using(engine=new AuthEngine(false,root,a=>{throw new Exception("unexpected WAN");})){
                engine.Start();engine.Connect(Config("healthy"));Online();Log("ready,1");
                var sampler=new Thread(Sample){IsBackground=true};sampler.Start();
                long target=long.Parse(args[1])*60000;
                do{
                    foreach(string name in new[]{"resume","switch","crash-once","offline","concurrent","reject-once","silent-once"}){
                        try{Case(name);}catch(Exception e){Interlocked.Increment(ref errors);Log("failure,"+e.GetType().Name);}
                        if(Interlocked.Read(ref active)>=target)break;
                    }
                    Stop();gateway="1";scenario="steady";engine.Connect(Config("healthy"));Online();
                    long until=Math.Min(target,Interlocked.Read(ref active)+600000);
                    while(Interlocked.Read(ref active)<until)Thread.Sleep(1000);
                }while(Interlocked.Read(ref active)<target);
                done=true;sampler.Join();Stop();
            }
            Log("finished,"+errors);return errors==0?0:1;
        }catch(Exception e){Log("fatal,"+e.GetType().Name);return 2;}
    }
}