using System;
using System.Collections.Generic;
using System.IO;
using System.Web.Script.Serialization;

// The reference host, not the portal or the control pipe, supplies this list.
internal static class HostStart {
    internal const string OriginsVariable="LUNAGI_TRUSTED_ORIGINS";

    internal static void Write(TextWriter output,string user,string password,string adapter,string dns,
                               string portal,bool autoPortalIP,bool direct) {
        var message=new Dictionary<string,object>{{"action","start"},{"user",user},{"password",password},
            {"interface",adapter},{"dns",dns},{"portal",portal},{"autoPortalIP",autoPortalIP},{"direct",direct}};
        var origins=Environment.GetEnvironmentVariable(OriginsVariable);
        if(!String.IsNullOrEmpty(origins)) message["trustedOrigins"]=origins.Split(';');
        // JSON escaping keeps credentials, portal and configuration values in one pipe frame.
        output.WriteLine(new JavaScriptSerializer().Serialize(message));
    }
}
