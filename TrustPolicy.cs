// A portal may announce endpoints, but it cannot delegate credential or session authority.
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;

internal sealed class TrustPolicy {
    readonly HashSet<string> allowed = new HashSet<string>(StringComparer.OrdinalIgnoreCase);

    internal TrustPolicy(IEnumerable<string> origins) {
        foreach (var entry in origins ?? new string[0]) {
            var u = Parse(entry);
            if (u.PathAndQuery != "/") throw new InvalidDataException("Not an origin");
            allowed.Add(Origin(u));
        }
    }

    static Uri Parse(string value) {
        Uri u;
        if (String.IsNullOrEmpty(value) || value.Any(c => Char.IsControl(c) || Char.IsWhiteSpace(c) || c == '\\') ||
            !Uri.TryCreate(value, UriKind.Absolute, out u) || u.Scheme != Uri.UriSchemeHttps ||
            String.IsNullOrEmpty(u.Host) || u.UserInfo != "" || u.Fragment != "")
            throw new InvalidDataException("Not an HTTPS endpoint");
        return u;
    }

    internal static string Origin(Uri u) { return u.GetLeftPart(UriPartial.Authority); }

    internal Uri Target(string value) {
        var u = Parse(value);
        if (!allowed.Contains(Origin(u))) throw new InvalidDataException("Origin is not authorized");
        return u;
    }

    internal string BindAuthentication(string ticket, string login) {
        var authorized = Origin(Target(ticket));
        SessionTarget(login, authorized);
        return authorized;
    }

    internal Uri SessionTarget(string value, string authenticationOrigin) {
        var u = Target(value);
        if (!String.Equals(Origin(u), authenticationOrigin, StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("Cross-origin authentication or session endpoint");
        return u;
    }
}
