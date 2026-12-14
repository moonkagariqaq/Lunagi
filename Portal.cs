using System;
using System.IO;
using System.Net;
using System.Linq;

// Read the two protocol fields only. Never import trust or redirect rules from HTML.
internal sealed class Portal {
    internal string Ticket,Login;
    const string Start="<!--//config.campus.js.chinatelecom.com";
    const string End="//config.campus.js.chinatelecom.com-->";
    static string One(string body,string tag) {
        string open="<"+tag+">",close="</"+tag+">";
        int a=body.IndexOf(open,StringComparison.Ordinal);
        int b=body.IndexOf(close,StringComparison.Ordinal);
        if(a<0||b<a+open.Length||a!=body.LastIndexOf(open,StringComparison.Ordinal)||
           b!=body.LastIndexOf(close,StringComparison.Ordinal)) throw new InvalidDataException();
        string value=body.Substring(a+open.Length,b-a-open.Length).Trim();
        if(value.StartsWith("<![CDATA[",StringComparison.Ordinal)&&value.EndsWith("]]>",StringComparison.Ordinal))
            value=value.Substring(9,value.Length-12);
        else value=value.Replace("&amp;","&");
        Uri u;
        if(value.Length>4096||value.Any(c=>c<=' '||c=='<'||c=='>'||c=='\\')||
            !Uri.TryCreate(value,UriKind.Absolute,out u)||u.UserInfo!=""||u.Fragment!=""||
            (u.Scheme!="http"&&u.Scheme!="https")) throw new InvalidDataException();
        return value;
    }

    internal static Portal Parse(string html) {
        int a=html.IndexOf(Start,StringComparison.Ordinal);
        int b=html.IndexOf(End,StringComparison.Ordinal);
        if(a<0||b<=a+Start.Length||a!=html.LastIndexOf(Start,StringComparison.Ordinal)||
           b!=html.LastIndexOf(End,StringComparison.Ordinal)) throw new InvalidDataException();
        string body=html.Substring(a+Start.Length,b-a-Start.Length);
        return new Portal{Ticket=One(body,"ticket-url"),Login=One(body,"auth-url")};
    }

    internal static byte[] Read(HttpWebRequest request,int limit,out string code,bool detectExternal=false,
        Func<HttpWebResponse,bool> portalStep=null) {
        using(var response=(HttpWebResponse)request.GetResponse()) {
            code=response.Headers["Error-Code"];
            if(portalStep!=null&&portalStep(response))return null;
            if(detectExternal && response.StatusCode==HttpStatusCode.NoContent && String.IsNullOrEmpty(code))
                return null;
            if(response.StatusCode!=HttpStatusCode.OK || response.ContentLength>limit)
                throw new InvalidDataException();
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

    // No network I/O. Never print URLs, query fields or server-supplied strings.
    internal static string Inspect() {
        char[] chars=new char[262145];
        int n=Console.In.ReadBlock(chars,0,chars.Length);
        if(n==chars.Length) throw new InvalidDataException();
        var p=Parse(new string(chars,0,n));
        var t=new Uri(p.Ticket);var l=new Uri(p.Login);
        return "ticket="+t.Scheme+" login="+l.Scheme+" sameAuthority="+
            (t.Authority==l.Authority)+" identity=unverified";
    }
}
