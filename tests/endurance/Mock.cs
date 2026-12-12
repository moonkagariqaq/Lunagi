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
        bool first=false;
        if(request.Contains("once")){
            string marker=Path.Combine(path,"once");
            first=!File.Exists(marker);
            if(first)File.WriteAllText(marker,"1");
        }
        if(first&&request.Contains("crash"))return;
        if(first&&request.Contains("reject")){Emit("rejected","denied");return;}
        Emit("online","online");Emit("schedule","180");
        bool silent=first&&request.Contains("silent");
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