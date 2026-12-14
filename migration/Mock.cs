using System;
using System.IO;
using System.Threading;
internal sealed class Mock : ICore {
    static readonly string Root=Environment.GetEnvironmentVariable("MR_FIXTURE");
    static bool Flag(string name){return File.Exists(Path.Combine(Root,name));}
    static void Note(string name){File.AppendAllText(Path.Combine(Root,"events"),name+Environment.NewLine);}
    public int Seconds {get{return 180;}}
    public void Login(Action attempt){
        attempt(); Note("login");
        if(Flag("reject"))throw new LoginDenied();
    }
    public void Heartbeat(){
        Note("heartbeat");
        if(Flag("wan"))throw new IOException();
    }
    public bool Logout(){Note("logout");return true;}
    public Link Sample(){
        if(Flag("freeze")) Thread.Sleep(60000);
        if(Flag("down"))return Link.Down;
        if(Flag("wan")||Flag("hint"))return Link.InternetLost;
        return Link.Up;
    }
    public static int Main(){
        return new HostLoop().Run((start,stop)=>{
            if(start.User!="演示"||start.Password!="模拟<&"||start.Interface!="模拟网卡"||
                start.Dns!="192.0.2.53"||start.Portal!="https://portal.invalid/"||!start.Direct||start.AutoPortalIP)
                throw new InvalidDataException();
            if(Flag("external"))throw new ExternalNetwork();
            return new Mock();
        });
    }
}
