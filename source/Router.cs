using System;
using System.Text;
using System.Net;
using System.Net.Sockets;
using System.IO;
using System.Xml;
using System.Linq;
using System.Diagnostics;
using System.Web;

internal static class Router {
    internal static bool Manual(Settings s) {
        return !String.IsNullOrEmpty(HttpUtility.ParseQueryString(new Uri(s.Portal).Query)["wlanuserip"]);
    }
    internal static bool Enabled(Settings s){return (s.Smart||s.AutoPortalIP)&&!Manual(s);}
    internal static string Entry(Settings s,string wan){
        return String.IsNullOrEmpty(wan)||!Enabled(s)?s.Portal:MainWindow.Route(s.Portal,1,wan);
    }
    static XmlDocument Request(Uri uri,string gateway,string service=null){
        if(uri.Scheme!="http"||uri.Host!=gateway||uri.UserInfo!="")throw new InvalidDataException();
        var req=(HttpWebRequest)WebRequest.Create(uri);
        req.Proxy=null;req.AllowAutoRedirect=false;req.Timeout=2200;req.ReadWriteTimeout=2000;
        if(service!=null){
            req.Method="POST";req.ContentType="text/xml; charset=utf-8";
            req.Headers["SOAPAction"]="\""+service+"#GetExternalIPAddress\"";
            var b=Encoding.UTF8.GetBytes("<?xml version=\"1.0\"?><s:Envelope xmlns:s=\"http://schemas.xmlsoap.org/soap/envelope/\" s:encodingStyle=\"http://schemas.xmlsoap.org/soap/encoding/\"><s:Body><u:GetExternalIPAddress xmlns:u=\""+service+"\"/></s:Body></s:Envelope>");
            req.ContentLength=b.Length;
            using(var w=req.GetRequestStream())w.Write(b,0,b.Length);
        }
        using(var response=req.GetResponse())
        using(var reader=XmlReader.Create(response.GetResponseStream(),new XmlReaderSettings{XmlResolver=null,DtdProcessing=DtdProcessing.Prohibit,MaxCharactersInDocument=262144})){
            var doc=new XmlDocument{XmlResolver=null};doc.Load(reader);return doc;
        }
    }
    static string FromDevice(Uri root,string gateway){
        var doc=Request(root,gateway);
        foreach(XmlNode node in doc.SelectNodes("//*[local-name()='service']")){
            var st=node.SelectSingleNode("*[local-name()='serviceType']");
            var control=node.SelectSingleNode("*[local-name()='controlURL']");
            if(st==null||control==null||!System.Text.RegularExpressions.Regex.IsMatch(st.InnerText,@"^urn:schemas-upnp-org:service:WAN(IP|PPP)Connection:[12]$"))continue;
            try{
                var reply=Request(new Uri(root,control.InnerText.Trim()),gateway,st.InnerText);
                var ip=reply.SelectSingleNode("//*[local-name()='NewExternalIPAddress']").InnerText.Trim();
                MainWindow.Route("http://localhost/",1,ip);
                return ip;
            }catch{}
        }
        return "";
    }
    internal static string Read(Adapter adapter){
        if(adapter==null||String.IsNullOrEmpty(adapter.Gateway))return "";
        try{
            var local=IPAddress.Parse(adapter.IP);
            using(var socket=new UdpClient(new IPEndPoint(local,0))){
                socket.Client.ReceiveTimeout=200;
                socket.Client.SetSocketOption(SocketOptionLevel.IP,SocketOptionName.MulticastInterface,local.GetAddressBytes());
                foreach(var host in new[]{adapter.Gateway,"239.255.255.250"}){
                    var msg=Encoding.ASCII.GetBytes("M-SEARCH * HTTP/1.1\r\nHOST: "+host+":1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n");
                    socket.Send(msg,msg.Length,new IPEndPoint(IPAddress.Parse(host),1900));
                }
                var timer=Stopwatch.StartNew();
                while(timer.ElapsedMilliseconds<1600){
                    IPEndPoint peer=null;byte[] bytes;
                    try{bytes=socket.Receive(ref peer);}catch(SocketException){continue;}
                    if(peer.Address.ToString()!=adapter.Gateway)continue;
                    foreach(var line in Encoding.ASCII.GetString(bytes).Split('\n')){
                        if(line.StartsWith("location:",StringComparison.OrdinalIgnoreCase))return FromDevice(new Uri(line.Substring(9).Trim()),adapter.Gateway);
                    }
                }
            }
        }catch{}
        return "";
    }
}
internal sealed class WanMonitor {
    string previous="";
    internal bool Changed(string initial,string current){
        bool changed=current!=""&&current!=initial&&current==previous;
        previous=current;return changed;
    }
}
