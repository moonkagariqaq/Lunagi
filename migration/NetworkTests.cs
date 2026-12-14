using System;
using System.IO;
using System.Linq;
using System.Net;
using System.Net.Sockets;
using System.Net.NetworkInformation;
using System.Text;
using System.Threading.Tasks;
using System.Web;
class NetworkTests {
    static void Check(bool ok){if(!ok)throw new Exception("network assertion failed");}
    static void Reject(Action f){try{f();}catch(InvalidDataException){return;}throw new Exception("accepted invalid input");}
    static void Main(){
        var all=NetworkInterface.GetAllNetworkInterfaces();
        var nic=all.FirstOrDefault(n=>n.OperationalStatus==OperationalStatus.Up&&n.NetworkInterfaceType!=NetworkInterfaceType.Loopback&&n.NetworkInterfaceType!=NetworkInterfaceType.Tunnel);
        if(nic!=null)Check(NetworkPath.Select(all,nic.Name.ToUpperInvariant()).Id==nic.Id);
        try{NetworkPath.Select(all,"missing-"+Guid.NewGuid());throw new Exception();}catch(InvalidOperationException){}
        Console.WriteLine("PASS adapter selection, missing interface refused; active adapter="+(nic!=null));
        var local=IPAddress.Parse("192.168.2.5");
        var input=new HostInput{Portal="https://entry.example/index",TrustedOrigins=new[]{"https://entry.example"},AutoPortalIP=true};
        Func<Uri> no=()=>{throw new Exception("unexpected probe");};
        var entry=new Uri(NetworkPath.Entry(input,local,()=>new Uri("http://other.example/login?wlanuserip=10.0.1.4&wlanacip=10.0.1.1&token=bad")));
        Check(entry.Host=="entry.example"&&!entry.Query.Contains("token")&&entry.Query.Contains("10.0.1.4")&&entry.Query.Contains("10.0.1.1"));
        Reject(()=>NetworkPath.Entry(input,local,()=>null));
        input.Direct=true;
        Check(NetworkPath.Entry(input,local,()=>null).Contains("192.168.2.5"));
        Check(NetworkPath.Entry(input,IPAddress.Parse("198.51.100.7"),no).Contains("198.51.100.7"));
        input.Portal+="?wlanuserip=10.1.1.1";
        Check(NetworkPath.Entry(input,local,no).Contains("10.1.1.1"));
        input.Portal+="&wlanuserip=10.1.1.2";
        Reject(()=>NetworkPath.Entry(input,local,no));
        input.Portal="http://entry.example/";
        Reject(()=>NetworkPath.Entry(input,local,no));
        Console.WriteLine("PASS manual, smart, router, untrusted hints and duplicate parameters");
        var source=IPAddress.Parse("127.0.0.2");
        using(var dns=new UdpClient(new IPEndPoint(IPAddress.Loopback,0))){
            var path=new NetworkPath(source,(IPEndPoint)dns.Client.LocalEndPoint);
            var lookup=Task.Run(()=>path.Resolve("entry.example"));
            dns.Client.ReceiveTimeout=3000;
            IPEndPoint peer=null;
            var q=dns.Receive(ref peer);
            Check(peer.Address.Equals(source));
            var r=q.Concat(new byte[]{192,12,0,1,0,1,0,0,0,30,0,4,192,0,2,9}).ToArray();
            r[2]=129;r[3]=128;r[7]=1;
            dns.Send(r,r.Length,peer);
            Check(lookup.Result.ToString()=="192.0.2.9");
            Reject(()=>NetworkPath.Answer(r.Take(r.Length-1).ToArray(),q,"entry.example"));
            r[0]^=1;
            Reject(()=>NetworkPath.Answer(r,q,"entry.example"));
            Console.WriteLine("PASS source-bound DNS, truncated and mismatched replies refused");
            ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;
            var listener=new TcpListener(IPAddress.Loopback,0);
            listener.Start();
            try {
                var target=new Uri("https://entry.example:"+((IPEndPoint)listener.LocalEndpoint).Port+"/");
                var req=path.Bound(target,IPAddress.Loopback);
                req.Timeout=3000;
                var pending=listener.AcceptTcpClientAsync();
                var send=Task.Run(()=>{try{using(req.GetResponse()){}throw new Exception();}catch(WebException){}});
                Check(pending.Wait(4000));
                using(var c=pending.Result){
                    Check(((IPEndPoint)c.Client.RemoteEndPoint).Address.Equals(source));
                    c.ReceiveTimeout=3000;
                    var reader=new BinaryReader(c.GetStream());
                    var header=reader.ReadBytes(5);
                    Check(header[0]==22&&Encoding.ASCII.GetString(reader.ReadBytes(header[3]*256+header[4])).Contains("entry.example"));
                }
                send.Wait();
                Console.WriteLine("PASS source-bound TCP, original DNS name in TLS ClientHello, incomplete TLS rejected");
            }finally{listener.Stop();}
        }
    }
}
