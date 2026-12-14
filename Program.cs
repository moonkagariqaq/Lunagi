using System;
using System.Web.Script.Serialization;

internal static class Program {
    static void Report(string kind,string value) {
        Console.WriteLine(new JavaScriptSerializer().Serialize(new {type=kind,message=value}));
    }
    internal static int Main(string[] args) {
        System.Net.ServicePointManager.SecurityProtocol=System.Net.SecurityProtocolType.Tls12;
        Session client=null;
        try {

            if(args.Length==1 && args[0]=="--inspect-portal") {
                Report("portal",Portal.Inspect());
                return 0;
            }
            if(args.Length!=0) throw new ArgumentException();
            var json=new JavaScriptSerializer{MaxJsonLength=16384,RecursionLimit=5};
            client=new Session(json.Deserialize<Settings>(Console.ReadLine()));
            client.Login();
            Report("online","authenticated");
            Report("schedule",client.Seconds.ToString());
            string line;
            while((line=Console.ReadLine())!=null) {
                var command=json.Deserialize<Command>(line);
                if(command.Action=="stop") break;
                if(command.Action!="check") continue;
                client.Heartbeat();
                Report("heartbeat","ok");
                Report("schedule",client.Seconds.ToString());
            }
            Report("stopped",client.Logout()?"confirmed":"unconfirmed");
            return 0;
        } catch(Exception) {
            Report("error",client==null?"configuration":client.Stage);
            return 1;
        }
    }
    public sealed class Command {public string Action {get;set;}}
}
