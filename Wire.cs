using System;
using System.IO;
using System.Text;
using System.Security.Cryptography;

// Wire format: each CBC layer includes its own IV prefix. TLS authenticates the peer.
internal static class Wire {
    static readonly Encoding Utf8 = new UTF8Encoding(false, true);

    internal static byte[] Layer(byte[] input, byte[] key, byte[] iv, bool opening) {
        using (var aes = Aes.Create()) {
            aes.Mode = CipherMode.CBC;
            aes.Padding = PaddingMode.None;
            aes.Key = key;
            aes.IV = iv;
            if (opening) {
                if (input.Length < 32 || input.Length % 16 != 0) throw new InvalidDataException();
                for (int i=0; i<16; i++) if (input[i]!=iv[i]) throw new InvalidDataException();
                using (var dec = aes.CreateDecryptor())
                    return dec.TransformFinalBlock(input,16,input.Length-16);
            }
            byte[] output = new byte[input.Length+16];
            Buffer.BlockCopy(iv,0,output,0,16);
            using (var enc = aes.CreateEncryptor()) {
                byte[] body = enc.TransformFinalBlock(input,0,input.Length);
                Buffer.BlockCopy(body,0,output,16,body.Length);
            }
            return output;
        }
    }

    internal static string Seal(Profile profile, string xml) {
        if(String.IsNullOrEmpty(xml) || xml.IndexOf((char)0)>=0) throw new InvalidDataException();
        byte[] plain = new byte[(Utf8.GetByteCount(xml)+15)/16*16];
        try {
            Utf8.GetBytes(xml,0,xml.Length,plain,0);
            return BitConverter.ToString(Layer(Layer(plain,profile.Key1,profile.IV,false),profile.Key2,profile.IV,false)).Replace("-","");
        } finally { Array.Clear(plain,0,plain.Length); }
    }

    internal static string Open(Profile profile, string hex) {
        if (hex.Length<96 || hex.Length%32!=0) throw new InvalidDataException();
        foreach(char c in hex) if(!Uri.IsHexDigit(c)) throw new InvalidDataException();
        byte[] raw = new byte[hex.Length/2];
        for(int i=0;i<raw.Length;i++) raw[i]=Convert.ToByte(hex.Substring(i*2,2),16);
        byte[] plain=Layer(Layer(raw,profile.Key2,profile.IV,true),profile.Key1,profile.IV,true);
        try {return Utf8.GetString(plain).TrimEnd('\0');}
        finally {Array.Clear(plain,0,plain.Length);}
    }

    internal static Profile Resolve(byte[] module) {
        Guid id;
        return TryReadId(module,out id) ? Profile.Lookup(id) : null;
    }

    // Restricted 001 format. This validates framing, not the origin of the data.
    internal static bool TryReadId(byte[] module,out Guid result) {
        result=Guid.Empty;
        if(module==null || module.Length<5 || module[0]!='0' || module[1]!='0' || module[2]!='1')
            return false;
        // Only two length-delimited header fields. No tail scanning or module execution.
        int pos=3;
        Guid? id=null;
        for(int i=0;i<2;i++) {
            if(pos>=module.Length) return false;
            int len=module[pos++];
            if(len>module.Length-pos) return false;
            Guid found;
            if(len==36 && Guid.TryParseExact(Encoding.ASCII.GetString(module,pos,len),"D",out found)) {
                if(id.HasValue && id.Value!=found) return false;
                id=found;
            }
            pos+=len;
        }
        if(!id.HasValue) return false;
        result=id.Value;
        return true;
    }
}
