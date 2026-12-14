using System;

// Fixed public compatibility parameters, never a trust anchor.
internal sealed class Profile {
    internal readonly string Id;
    internal readonly byte[] Key1, Key2, IV;

    internal Profile(string id, byte[] first, byte[] second, byte[] iv) {
        Id=id; Key1=first; Key2=second; IV=iv;
    }

    // xxmod/EsurfingGo (MIT)
    internal static readonly Profile Legacy = new Profile(
        "CAFBCBAD-B6E7-4CAB-8A67-14D39F00CE1E",
        new byte[] {85, 72, 91, 122, 124, 109, 62, 42, 108, 86, 77, 45, 34, 103, 86, 77},
        new byte[] {78, 37, 83, 113, 95, 122, 90, 92, 96, 69, 99, 72, 102, 36, 101, 80},
        new byte[] {84, 103, 112, 117, 96, 115, 90, 92, 105, 64, 66, 102, 115, 90, 125, 94});

    // ESurfingClient-CVersion 5a60652, KeyData.c (Apache-2.0), split into two AES keys.
    internal static readonly Profile Windows = new Profile(
        "0E045477-EF58-46D8-BEE5-8D9D577C91F3",
        new byte[] {33, 87, 80, 42, 112, 45, 71, 66, 92, 105, 45, 63, 117, 60, 105, 73},
        new byte[] {41, 98, 71, 110, 38, 64, 65, 89, 45, 66, 116, 91, 121, 113, 77, 102},
        new byte[] {108, 41, 101, 66, 121, 39, 100, 121, 40, 121, 95, 33, 112, 47, 119, 74});

    internal static Profile Lookup(Guid id) {
        if(id==new Guid(Legacy.Id)) return Legacy;
        if(id==new Guid(Windows.Id)) return Windows;
        return null;
    }
}
