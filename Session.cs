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
    public string PortalUrl {get;set;}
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
    public Dictionary<string,string> CertificateSha256 {get;set;}
    public string[] TrustedOrigins {get;set;}
}

internal sealed class Session {
    const string Agent="CCTP/WinSVR5/1068";
    readonly string id=Guid.NewGuid().ToString("D");
    readonly Settings config;
    readonly TrustPolicy trust;
    readonly string authenticationOrigin;
    string ticket,keep,term;
    internal string Stage { get; private set; }
    internal int Seconds { get; private set; }

    internal bool External {get;private set;}
    readonly IPAddress localAddress;
    readonly Func<Uri,HttpWebRequest> transport;
    internal Action BeforeLogin {get;set;}
    internal Func<bool> Cancelled {get;set;}
    internal bool Rejected {get;private set;}
    internal Session(Settings input, IPAddress source=null, Func<Uri,HttpWebRequest> route=null) {
        transport=route;
        localAddress=source;
        config=input;
        trust=new TrustPolicy(input.TrustedOrigins);
        if(!String.IsNullOrEmpty(input.PortalUrl)) {
            if(input.LoginUrl!=null||input.TicketUrl!=null) throw new InvalidDataException();
            var request=Request(input.PortalUrl);
            string status;
            byte[] page=Portal.Read(request,262144,out status,source!=null);
            if(page==null){External=true;return;}
            if(!String.IsNullOrEmpty(status)&&status!="0") throw new InvalidDataException();
            var parsed=Portal.Parse(Encoding.UTF8.GetString(page));
            input.TicketUrl=parsed.Ticket;
            input.LoginUrl=parsed.Login;
        }
        authenticationOrigin=trust.BindAuthentication(input.TicketUrl,input.LoginUrl);
    }

    HttpWebRequest Request(string address, bool session=false) {
        var target=session?trust.SessionTarget(address,authenticationOrigin):trust.Target(address);
        var req=transport==null?(HttpWebRequest)WebRequest.Create(target):transport(target);
        if(localAddress!=null&&transport==null)
            req.ServicePoint.BindIPEndPointDelegate=(point,remote,retry)=>{
                if(retry!=0)throw new InvalidOperationException();
                return new IPEndPoint(localAddress,0);
            };
        req.UseDefaultCredentials=false;
        // An operator-supplied leaf fingerprint narrows normal Windows PKI trust.
        // Never learn a fingerprint from discovery or use it to accept an invalid chain.
        if(config.CertificateSha256!=null) {
            string pin;
            if(!config.CertificateSha256.TryGetValue(target.GetLeftPart(UriPartial.Authority),out pin) ||
                pin==null || pin.Length!=64 || !pin.All(Uri.IsHexDigit)) throw new InvalidDataException();
            req.ServerCertificateValidationCallback=(sender,certificate,chain,errors)=>{
                if(errors!=System.Net.Security.SslPolicyErrors.None || certificate==null) return false;
                using(var sha=SHA256.Create()) {
                    string actual=BitConverter.ToString(sha.ComputeHash(certificate.GetRawCertData())).Replace("-","");
                    return String.Equals(pin,actual,StringComparison.OrdinalIgnoreCase);
                }
            };
        }
        req.AllowAutoRedirect=false;
        req.Proxy=null;
        req.KeepAlive=false;
        req.Timeout=req.ReadWriteTimeout=12000;
        req.UserAgent=Agent;
        return req;
    }

    byte[] Post(string address,string payload,string action,out bool updated) {
        bool negotiate=action=="negotiate";
        var req=Request(address,true);
        req.Method="POST";
        req.ContentType="application/x-www-form-urlencoded";
        req.Accept="text/html,text/xml,application/xhtml+xml,application/x-javascript,*/*";
        req.Headers["Client-ID"]=id;
        req.Headers["Algo-ID"]=negotiate?Guid.Empty.ToString():profile.Id;
        if(!String.IsNullOrEmpty(config.SchoolId)) req.Headers["CDC-SchoolId"]=config.SchoolId;
        if(!String.IsNullOrEmpty(config.Domain)) req.Headers["CDC-Domain"]=config.Domain;
        if(!String.IsNullOrEmpty(config.Area)) req.Headers["CDC-Area"]=config.Area;
        byte[] data=Encoding.ASCII.GetBytes(payload);
        // Compatibility checksum only.
        using(var hash=MD5.Create())
            req.Headers["CDC-Checksum"]=BitConverter.ToString(hash.ComputeHash(data)).Replace("-","").ToLowerInvariant();
        req.ContentLength=data.Length;
        if(action!="logout" && Cancelled!=null && Cancelled())throw new OperationCanceledException();
        if(action=="login" && BeforeLogin!=null)BeforeLogin();
        using(var stream=req.GetRequestStream()) stream.Write(data,0,data.Length);
        string code;
        byte[] result=Portal.Read(req,negotiate||action=="ticket"?8388608:262144,out code);
        updated=code=="200" && (negotiate||action=="ticket");
        if(!updated && !String.IsNullOrEmpty(code) && code!="0") throw new InvalidDataException();
        return result;
    }

    Profile profile;

    void RequireProfile(byte[] data) {
        Guid id;
        if(!Wire.TryReadId(data,out id)) {
            Stage=Stage=="ticket"?"invalid_update":"invalid_negotiation";
            throw new InvalidDataException();
        }
        profile=Profile.Lookup(id);
        if(profile==null) {
            Stage="unsupported_algorithm";
            throw new InvalidDataException();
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
        bool updated;
        string body=Wire.Seal(profile,text);
        byte[] data=Post(url,body,action,out updated);
        if(updated) {
            // Only a credential-free ticket request can be repeated, once, with the same client ID.
            RequireProfile(data);
            body=Wire.Seal(profile,text);
            data=Post(url,body,action,out updated);
            if(updated) {Stage="negotiation_loop";throw new InvalidDataException();}
        }
        if(data.Length>262144) throw new InvalidDataException();
        string plain=Wire.Open(profile,Encoding.ASCII.GetString(data).Trim());
        var settings=new XmlReaderSettings{DtdProcessing=DtdProcessing.Prohibit,XmlResolver=null,MaxCharactersInDocument=131072};
        using(var reader=XmlReader.Create(new StringReader(plain),settings)) {
            var root=XDocument.Load(reader).Root;
            if(root.Name!="response") throw new InvalidDataException();
            string code=Field(root,"response-code");
            if(code!="" && code!="0") {
                Rejected=action=="login";
                throw new InvalidDataException();
            }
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
            bool updated;
            RequireProfile(Post(config.TicketUrl,Guid.Empty.ToString(),"negotiate",out updated));
            ticket=Field(Exchange(config.TicketUrl,"ticket"),"ticket");
            if(ticket=="") throw new InvalidDataException();
            var result=Exchange(config.LoginUrl,"login");
            string k=Field(result,"keep-url"),t=Field(result,"term-url");
            trust.SessionTarget(k,authenticationOrigin);
            if(t!="") trust.SessionTarget(t,authenticationOrigin);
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
        } catch(WebException) {
            // A peer closing after POST does not confirm logout. Never replay it.
            return false;
        } catch(InvalidDataException) { return false; }
          catch(XmlException) { return false; }
          catch(InvalidOperationException) { return false; }
          catch(DecoderFallbackException) { return false; }
          catch(CryptographicException) { return false; }
          catch(IOException) { return false; }
        finally {ticket=keep=term=null;}
    }
}
