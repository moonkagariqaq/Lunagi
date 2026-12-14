using System;
using System.IO;
using System.Net;
using System.Text;
using System.Linq;
using System.Xml;
using System.Xml.Linq;
using System.Security.Cryptography;
using System.Collections.Generic;

internal sealed class Settings {
    public string TicketUrl {get;set;}
    public string LoginUrl {get;set;}
    public string User {get;set;}
    public string Password {get;set;}
    public string IP {get;set;}
    public string Gateway {get;set;}
    public string Mac {get;set;}
    public string SchoolId {get;set;}
    public string Area {get;set;}
    public string Domain {get;set;}
    public string[] TrustedOrigins {get;set;}
}

internal sealed class Session {
    const string Agent="CCTP/WinSVR5/1068";
    readonly string id=Guid.NewGuid().ToString("D");
    readonly Settings config;
    readonly HashSet<string> origins=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
    string ticket,keep,term;
    internal string Stage { get; private set; }
    internal int Seconds { get; private set; }

    internal Session(Settings input) {
        config=input;
        foreach(string origin in input.TrustedOrigins ?? new string[0]) {
            Uri u=new Uri(origin,UriKind.Absolute);
            if(u.Scheme!="https" || u.UserInfo!="" || u.PathAndQuery!="/" || u.Fragment!="")
                throw new InvalidDataException();
            origins.Add(u.GetLeftPart(UriPartial.Authority));
        }
        Target(input.LoginUrl);
        Target(input.TicketUrl);
    }

    Uri Target(string address) {
        Uri u;
        if(!Uri.TryCreate(address,UriKind.Absolute,out u) || u.Scheme!="https" ||
           u.UserInfo!="" || u.Fragment!="" || !origins.Contains(u.GetLeftPart(UriPartial.Authority)))
            throw new InvalidDataException();
        return u;
    }

    byte[] Post(string address,string payload,bool negotiate) {
        var req=(HttpWebRequest)WebRequest.Create(Target(address));
        req.Method="POST";
        req.AllowAutoRedirect=false;
        req.Proxy=null;
        req.KeepAlive=false;
        req.Timeout=req.ReadWriteTimeout=12000;
        req.UserAgent=Agent;
        req.ContentType="application/x-www-form-urlencoded";
        req.Accept="text/html,text/xml,application/xhtml+xml,application/x-javascript,*/*";
        req.Headers["Client-ID"]=id;
        req.Headers["Algo-ID"]=negotiate?Guid.Empty.ToString():Profile.Id;
        if(!String.IsNullOrEmpty(config.SchoolId)) req.Headers["CDC-SchoolId"]=config.SchoolId;
        if(!String.IsNullOrEmpty(config.Domain)) req.Headers["CDC-Domain"]=config.Domain;
        if(!String.IsNullOrEmpty(config.Area)) req.Headers["CDC-Area"]=config.Area;
        byte[] data=Encoding.ASCII.GetBytes(payload);
        // Compatibility checksum only.
        using(var hash=MD5.Create())
            req.Headers["CDC-Checksum"]=BitConverter.ToString(hash.ComputeHash(data)).Replace("-","").ToLowerInvariant();
        req.ContentLength=data.Length;
        using(var stream=req.GetRequestStream()) stream.Write(data,0,data.Length);
        using(var response=(HttpWebResponse)req.GetResponse()) {
            int limit=negotiate?8388608:262144;
            var error=response.Headers["Error-Code"];
            if(response.StatusCode!=HttpStatusCode.OK || response.ContentLength>limit ||
               (!String.IsNullOrEmpty(error) && error!="0")) throw new InvalidDataException();
            using(var input=response.GetResponseStream())
            using(var output=new MemoryStream()) {
                byte[] buf=new byte[8192];int n;
                while((n=input.Read(buf,0,buf.Length))>0) {
                    if(output.Length+n>limit) throw new InvalidDataException();
                    output.Write(buf,0,n);
                }
                return output.ToArray();
            }
        }
    }

    static string Field(XElement x,string name) {
        var item=x.Elements(name).SingleOrDefault();
        if(item==null) return "";
        if(item.HasElements) throw new InvalidDataException();
        return item.Value.Trim();
    }

    XElement Exchange(string url,string action) {
        Stage=action;
        var x=new XElement("request",new XElement("user-agent",Agent),new XElement("client-id",id));
        if(action=="login") x.Add(new XElement("ticket",ticket));
        x.Add(new XElement("local-time",DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss",System.Globalization.CultureInfo.InvariantCulture)));
        if(action=="login") {
            x.Add(new XElement("userid",config.User),new XElement("passwd",config.Password));
        } else {
            string alias=id.Substring(0,10);
            x.Add(new XElement("host-name",alias),new XElement("ipv4",config.IP));
            if(action!="ticket") x.Add(new XElement("ticket",ticket));
            x.Add(new XElement("ipv6",""),new XElement("mac",config.Mac),new XElement("ostag",alias));
            if(action=="ticket") x.Add(new XElement("gwip",config.Gateway));
        }
        string text="<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"+x.ToString(SaveOptions.DisableFormatting);
        byte[] data=Post(url,Wire.Seal(text),false);
        string plain=Wire.Open(Encoding.ASCII.GetString(data).Trim());
        var settings=new XmlReaderSettings{DtdProcessing=DtdProcessing.Prohibit,XmlResolver=null,MaxCharactersInDocument=131072};
        using(var reader=XmlReader.Create(new StringReader(plain),settings)) {
            var root=XDocument.Load(reader).Root;
            if(root.Name!="response") throw new InvalidDataException();
            string code=Field(root,"response-code");
            if(code!="" && code!="0") throw new InvalidDataException();
            return root;
        }
    }

    static int Interval(string s) {
        int n;
        if(!Int32.TryParse(s,out n)||n<1||n>3600) throw new InvalidDataException();
        return n;
    }

    internal void Login() {
        try {
            Stage="input";
            if(String.IsNullOrWhiteSpace(config.User)||String.IsNullOrEmpty(config.Password))
                throw new InvalidDataException();
            Stage="negotiate";
            byte[] module=Post(config.TicketUrl,Guid.Empty.ToString(),true);
            if(!Wire.Recognized(module)){Stage="unsupported_algorithm";throw new InvalidDataException();}
            ticket=Field(Exchange(config.TicketUrl,"ticket"),"ticket");
            if(ticket=="") throw new InvalidDataException();
            var result=Exchange(config.LoginUrl,"login");
            string k=Field(result,"keep-url"),t=Field(result,"term-url");
            Target(k);
            if(t!="") Target(t);
            keep=k;term=t;
            string interval=Field(result,"keep-retry");
            Seconds=interval==""?180:Interval(interval);
        } finally { config.User=config.Password=null; }
    }
    internal void Heartbeat() {
        var result=Exchange(keep,"heartbeat");
        string s=Field(result,"interval");
        if(s=="" && Field(result,"response-code")=="0") s=Field(result,"keep-retry");
        Seconds=Interval(s);
    }
    internal bool Logout() {
        try {
            if(String.IsNullOrEmpty(term)) return false;
            return Field(Exchange(term,"logout"),"response-code")=="0";
        } finally {ticket=keep=term=null;}
    }
}
