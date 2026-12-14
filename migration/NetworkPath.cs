using System;
using System.Net;
using System.Net.Sockets;
using System.Net.NetworkInformation;
using System.IO;
using System.Text;
using System.Linq;
using System.Web;
using System.Security.Cryptography;

internal sealed class NetworkPath {
    readonly IPAddress source;
    readonly IPEndPoint resolver;
    internal NetworkPath(IPAddress local,IPEndPoint dns){source=local;resolver=dns;}
    internal static bool Valid(IPAddress ip) {
        if(ip==null||ip.AddressFamily!=AddressFamily.InterNetwork||IPAddress.IsLoopback(ip))return false;
        var b=ip.GetAddressBytes();
        return b[0]>0&&b[0]<224&&!(b[0]==169&&b[1]==254);
    }
    static IPAddress Address(string s) {
        IPAddress a;
        if(!IPAddress.TryParse(s,out a)||!Valid(a)||s!=a.ToString())throw new InvalidDataException();
        return a;
    }
    internal static NetworkInterface Select(NetworkInterface[] all,string name) {
        return all.Single(n=>n.OperationalStatus==OperationalStatus.Up&&
            n.NetworkInterfaceType!=NetworkInterfaceType.Loopback&&n.NetworkInterfaceType!=NetworkInterfaceType.Tunnel&&
            String.Equals(n.Name,name,StringComparison.OrdinalIgnoreCase));
    }
    internal static NetworkPath Create(NetworkInterface nic,IPAddress local,string dns) {
        var server=String.IsNullOrEmpty(dns)?nic.GetIPProperties().DnsAddresses.FirstOrDefault(Valid):Address(dns);
        return new NetworkPath(local,server==null?null:new IPEndPoint(server,53));
    }
    static int Word(byte[] b,int p){return b[p]*256+b[p+1];}
    static string Name(byte[] b,ref int pos) {
        int p=pos,end=-1;
        var name=new StringBuilder();
        for(int i=0;i<128&&p<b.Length;i++){
            int n=b[p++];
            if(n==0){pos=end<0?p:end;return name.ToString();}
            if(n>=192&&p<b.Length){
                int next=(n-192)*256+b[p++];
                if(next>=p-2)throw new InvalidDataException();
                if(end<0)end=p;
                p=next;continue;
            }
            if(n>63||p+n>b.Length||name.Length+n>254)break;
            if(name.Length>0)name.Append('.');
            for(int j=0;j<n;j++){
                byte c=b[p++];
                if(c<=32||c>=127||c==46)throw new InvalidDataException();
                name.Append((char)c);
            }
        }
        throw new InvalidDataException();
    }
    internal static IPAddress Answer(byte[] r,byte[] q,string host) {
        if(r.Length<q.Length||Word(r,0)!=Word(q,0)||(Word(r,2)&0xfa0f)!=0x8000||
           Word(r,4)!=1||!r.Skip(12).Take(q.Length-12).SequenceEqual(q.Skip(12)))throw new InvalidDataException();
        int p=q.Length;
        for(int i=0;i<Word(r,6);i++){
            var owner=Name(r,ref p);
            if(p+10>r.Length)break;
            int type=Word(r,p),cls=Word(r,p+2),len=Word(r,p+8);
            p+=10;
            if(p+len>r.Length)break;
            if(cls==1&&String.Equals(owner,host,StringComparison.OrdinalIgnoreCase)){
                if(type==1&&len==4){
                    var ip=new IPAddress(new[]{r[p],r[p+1],r[p+2],r[p+3]});
                    if(Valid(ip))return ip;
                }
                if(type==5){int at=p;host=Name(r,ref at);if(at!=p+len)break;}
            }
            p+=len;
        }
        throw new InvalidDataException();
    }
    internal IPAddress Resolve(string host) {
        IPAddress ip;
        if(IPAddress.TryParse(host,out ip))return Address(host);
        if(resolver==null||host.Length>253)throw new InvalidDataException();
        var id=new byte[2];
        using(var rng=RandomNumberGenerator.Create())rng.GetBytes(id);
        using(var msg=new MemoryStream())
        using(var udp=new UdpClient(new IPEndPoint(source,0))){
            msg.Write(new byte[]{id[0],id[1],1,0,0,1,0,0,0,0,0,0},0,12);
            foreach(var label in host.Split('.')){
                if(label.Length<1||label.Length>63)throw new InvalidDataException();
                msg.WriteByte((byte)label.Length);
                msg.Write(Encoding.ASCII.GetBytes(label),0,label.Length);
            }
            msg.Write(new byte[]{0,0,1,0,1},0,5);
            var q=msg.ToArray();
            udp.Client.ReceiveTimeout=1800;
            udp.Connect(resolver);
            udp.Send(q,q.Length);
            IPEndPoint peer=null;
            return Answer(udp.Receive(ref peer),q,host);
        }
    }
    internal HttpWebRequest Request(Uri target) {
        return Bound(target,Resolve(target.IdnHost));
    }
    internal HttpWebRequest Bound(Uri target,IPAddress remoteAddress) {
        var dest=new UriBuilder(target){Host=remoteAddress.ToString()};
        var req=(HttpWebRequest)WebRequest.Create(dest.Uri);
        // Framework HttpWebRequest uses Host for the TLS peer name as well as HTTP.
        req.Host=target.Authority;
        req.Proxy=null;req.AllowAutoRedirect=false;req.KeepAlive=false;
        req.ServicePoint.BindIPEndPointDelegate=(point,remote,retry)=>{
            if(retry!=0)throw new InvalidOperationException();
            return new IPEndPoint(source,0);
        };
        return req;
    }
    internal Uri Probe() {
        foreach(var name in new[]{"connectivitycheck.platform.hicloud.com","wifi.vivo.com.cn"}){
            try {
                var req=Request(new Uri("http://"+name+"/generate_204"));
                req.Timeout=req.ReadWriteTimeout=2200;
                req.CachePolicy=new System.Net.Cache.RequestCachePolicy(System.Net.Cache.RequestCacheLevel.BypassCache);
                using(var res=(HttpWebResponse)req.GetResponse()){
                    Uri hint;
                    if((int)res.StatusCode>=300&&(int)res.StatusCode<400&&
                       Uri.TryCreate(res.Headers["Location"],UriKind.Absolute,out hint)&&
                       (hint.Scheme=="http"||hint.Scheme=="https")&&hint.UserInfo==""&&hint.Fragment==""){
                        var fields=HttpUtility.ParseQueryString(hint.Query);
                        Address(fields["wlanuserip"]);
                        if(fields["wlanacip"]!=null)Address(fields["wlanacip"]);
                        return hint;
                    }
                }
            }catch(WebException){}catch(SocketException){}catch(InvalidDataException){}
        }
        return null;
    }
    internal static string Entry(HostInput start,IPAddress local,Func<Uri> probe) {
        var u=new UriBuilder(new TrustPolicy(start.TrustedOrigins).Target(start.Portal));
        var q=HttpUtility.ParseQueryString(u.Query);
        if(String.IsNullOrEmpty(q["wlanacip"])&&u.Host=="121.8.177.212")q["wlanacip"]="119.146.175.80";
        if(String.IsNullOrEmpty(q["wlanuserip"])){
            var b=local.GetAddressBytes();
            bool lan=b[0]==10||(b[0]==172&&b[1]>=16&&b[1]<=31)||(b[0]==192&&b[1]==168);
            if(start.AutoPortalIP&&lan){
                var hint=probe();
                if(hint!=null){
                    var found=HttpUtility.ParseQueryString(hint.Query);
                    q["wlanuserip"]=Address(found["wlanuserip"]).ToString();
                    if(String.IsNullOrEmpty(q["wlanacip"])&&found["wlanacip"]!=null)
                        q["wlanacip"]=Address(found["wlanacip"]).ToString();
                }
            }
            if(String.IsNullOrEmpty(q["wlanuserip"])&&(start.Direct||(start.AutoPortalIP&&!lan)))
                q["wlanuserip"]=local.ToString();
            if(start.AutoPortalIP&&String.IsNullOrEmpty(q["wlanuserip"]))throw new InvalidDataException();
        }
        foreach(var key in new[]{"wlanuserip","wlanacip"})if(q[key]!=null)Address(q[key]);
        u.Query=q.ToString();
        return u.Uri.AbsoluteUri;
    }
}
