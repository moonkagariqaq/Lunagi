using System;
using System.IO;
using System.Text;
using System.Security.Cryptography;

// Wire format: each CBC layer includes its own IV prefix. TLS authenticates the peer.
internal static class Wire {
    static readonly Encoding Utf8 = new UTF8Encoding(false, true);

    static byte[] Layer(byte[] input, byte[] key, bool opening) {
        using (var aes = Aes.Create()) {
            aes.Mode = CipherMode.CBC;
            aes.Padding = PaddingMode.None;
            aes.Key = key;
            aes.IV = Profile.IV;
            if (opening) {
                if (input.Length < 32 || input.Length % 16 != 0) throw new InvalidDataException();
                for (int i=0; i<16; i++) if (input[i]!=Profile.IV[i]) throw new InvalidDataException();
                using (var dec = aes.CreateDecryptor())
                    return dec.TransformFinalBlock(input,16,input.Length-16);
            }
            byte[] output = new byte[input.Length+16];
            Buffer.BlockCopy(Profile.IV,0,output,0,16);
            using (var enc = aes.CreateEncryptor()) {
                byte[] body = enc.TransformFinalBlock(input,0,input.Length);
                Buffer.BlockCopy(body,0,output,16,body.Length);
            }
            return output;
        }
    }

    internal static string Seal(string xml) {
        byte[] plain = new byte[(Utf8.GetByteCount(xml)+15)/16*16];
        try {
            Utf8.GetBytes(xml,0,xml.Length,plain,0);
            return BitConverter.ToString(Layer(Layer(plain,Profile.Key1,false),Profile.Key2,false)).Replace("-","");
        } finally { Array.Clear(plain,0,plain.Length); }
    }

    internal static string Open(string hex) {
        if (hex.Length<96 || hex.Length%32!=0) throw new InvalidDataException();
        byte[] raw = new byte[hex.Length/2];
        for(int i=0;i<raw.Length;i++) raw[i]=Convert.ToByte(hex.Substring(i*2,2),16);
        byte[] plain=Layer(Layer(raw,Profile.Key2,true),Profile.Key1,true);
        try {return Utf8.GetString(plain).TrimEnd('\0');}
        finally {Array.Clear(plain,0,plain.Length);}
    }

    internal static bool Recognized(byte[] module) {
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
        return id.HasValue && id.Value==new Guid(Profile.Id);
    }
}
