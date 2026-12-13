using System;
using System.IO;
using System.Diagnostics;
using System.Threading;
class Mock {
    static void Emit(string type,string text){
        Console.WriteLine("{\"type\":\""+type+"\",\"message\":\""+text+"\"}");
    }
    static void Main(){
        string request=Console.ReadLine();
        if(request==null)return;
        string path=Environment.GetEnvironmentVariable("MOON_RUN");
        File.WriteAllText(Path.Combine(path,"child.pid"),Process.GetCurrentProcess().Id.ToString());
        File.AppendAllText(Path.Combine(path,"mock.csv"),Process.GetCurrentProcess().Id+",login"+Environment.NewLine);
        Emit("login_attempt","1");
        bool first=false;
        if(request.Contains("once")){
            string marker=Path.Combine(path,"once");
            first=!File.Exists(marker);
            if(first)File.WriteAllText(marker,"1");
        }
        if(first&&request.Contains("crash"))return;
        if(first&&request.Contains("twice")){File.WriteAllText(Path.Combine(path,"second"),"1");return;}
        if(File.Exists(Path.Combine(path,"second"))){File.Delete(Path.Combine(path,"second"));return;}
        if(first&&request.Contains("reject")){Emit("rejected","denied");return;}
        Emit("online","online");Emit("schedule","180");
        bool silent=first&&(request.Contains("silent")||request.Contains("frozen"));
        int seq=1;
        Emit("idle","1");
        if(first&&request.Contains("frozen"))Thread.Sleep(60000);
        if(request.Contains("delay")){Emit("busy","2");Thread.Sleep(22000);seq=3;Emit("idle","3");Emit("idle","1");}
        using(var pulse=new Timer(_=>{if(!silent)Emit("idle",Interlocked.Increment(ref seq).ToString());},null,6000,6000)){
        Action beat=()=>{if(!silent){Emit("heartbeat","ok");Emit("schedule","180");}};
        using(var timer=new Timer(_=>beat(),null,180000,180000)){
            string line;
            while((line=Console.ReadLine())!=null){
                if(line.Contains("stop"))return;
                if(line.Contains("check"))beat();
            }
        }
        }
    }
}