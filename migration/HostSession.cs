using System;
using System.IO;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Web;

internal sealed class HostSession : ICore {
    readonly string adapterId;
    readonly IPAddress address;
    readonly Session session;
    readonly Func<bool> stopped;
    readonly dynamic network;
    public int Seconds {get{return session.Seconds;}}
    static IPAddress IPv4(NetworkInterface n) {
        return n.GetIPProperties().UnicastAddresses.Select(a=>a.Address)
            .FirstOrDefault(NetworkPath.Valid);
    }
    public HostSession(HostInput start,Func<bool> cancelled) {
        stopped=cancelled;
        var nic=NetworkPath.Select(NetworkInterface.GetAllNetworkInterfaces(),start.Interface);
        adapterId=nic.Id;address=IPv4(nic);
        if(address==null)throw new InvalidDataException();
        var path=NetworkPath.Create(nic,address,start.Dns);
        var cfg=new Settings{PortalUrl=NetworkPath.Entry(start,address,path.Probe),TrustedOrigins=start.TrustedOrigins,
            User=start.User,Password=start.Password,Mac=BitConverter.ToString(nic.GetPhysicalAddress().GetAddressBytes()).Replace("-",":").ToLowerInvariant()};
        // One adapter per child process. Do not grant authority from a discovered URL.
        session=new Session(cfg,address,path.Request);
        if(session.External)throw new ExternalNetwork();
        var query=HttpUtility.ParseQueryString(new Uri(cfg.TicketUrl).Query);
        cfg.IP=query["wlanuserip"];
        if(String.IsNullOrEmpty(cfg.IP)&&start.Direct&&!start.AutoPortalIP) cfg.IP=address.ToString();
        cfg.Gateway=query["wlanacip"];
        foreach(var field in new[]{cfg.IP,cfg.Gateway}){
            IPAddress ip;
            if(!IPAddress.TryParse(field,out ip)||!NetworkPath.Valid(ip)||field!=ip.ToString())
                throw new InvalidDataException();
        }
        try {network=Activator.CreateInstance(Type.GetTypeFromCLSID(new Guid("DCB00C01-570F-4A9B-8D69-199FDBA5723B")));}
        catch(Exception){network=null;}
    }
    public Link Sample() {
        try {
            var nic=NetworkInterface.GetAllNetworkInterfaces().FirstOrDefault(n=>n.Id==adapterId);
            if(nic==null||nic.OperationalStatus!=OperationalStatus.Up||!address.Equals(IPv4(nic)))return Link.Down;
            // Windows aggregate connectivity can only trigger a check, never a logout.
            if(network!=null)return network.IsConnectedToInternet?Link.Up:Link.InternetLost;
        } catch(Exception){}
        return Link.Unknown;
    }
    public void Login(Action attempt) {
        session.BeforeLogin=attempt;
        session.Cancelled=stopped;
        try {session.Login();}
        catch(InvalidDataException){if(session.Rejected)throw new LoginDenied();throw;}
    }
    public void Heartbeat(){session.Heartbeat();}
    public bool Logout(){return session.Logout();}
    public static int Main() {
        ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;
        return new HostLoop().Run((start,cancelled)=>new HostSession(start,cancelled));
    }
}
