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

    // Three modified TEA permutations. Reverse the same 64 half-rounds per key
    // when opening. Neither this codec nor the advertised ID authenticates a peer.
    static void Tea(byte[] data,uint[] words,bool open) {
        unchecked {
            uint[] pair=new uint[2];
            for(int offset=0;offset<data.Length;offset+=8) {
                for(int i=0;i<8;i++)pair[i/4]=(pair[i/4]<<8)|data[offset+i];
                for(int step=0;step<192;step++) {
                    int index=open?191-step:step;
                    int side=index&1;
                    uint sum=(uint)(((index%64+1)/2)*0x9E3779B9u);
                    int slot=(index/64)*4+(int)((sum>>(11*side))&3);
                    uint v=pair[1-side];
                    uint change=(v^sum)+words[slot]+((v<<4)^(v>>5));
                    pair[side]+=open?0u-change:change;
                }
                for(int i=0;i<8;i++)data[offset+i]=(byte)(pair[i/4]>>(24-8*(i%4)));
            }
            Array.Clear(pair,0,2);
        }
    }

    internal static string Seal(Profile profile, string xml) {
        if(String.IsNullOrEmpty(xml) || xml.IndexOf((char)0)>=0) throw new InvalidDataException();
        int block=profile.TeaWords==null?16:8;
        byte[] plain = new byte[(Utf8.GetByteCount(xml)+block-1)/block*block];
        try {
            Utf8.GetBytes(xml,0,xml.Length,plain,0);
            if(profile.TeaWords!=null){
                Tea(plain,profile.TeaWords,false);
                return BitConverter.ToString(plain).Replace("-","");
            }
            return BitConverter.ToString(Layer(Layer(plain,profile.Key1,profile.IV,false),profile.Key2,profile.IV,false)).Replace("-","");
        } finally { Array.Clear(plain,0,plain.Length); }
    }

    internal static string Open(Profile profile, string hex) {
        if (profile.TeaWords==null ? (hex.Length<96 || hex.Length%32!=0) : (hex.Length<16 || hex.Length%16!=0)) throw new InvalidDataException();
        foreach(char c in hex) if(!Uri.IsHexDigit(c)) throw new InvalidDataException();
        byte[] raw = new byte[hex.Length/2];
        for(int i=0;i<raw.Length;i++) raw[i]=Convert.ToByte(hex.Substring(i*2,2),16);
        byte[] plain=raw;
        if(profile.TeaWords!=null)Tea(plain,profile.TeaWords,true);
        else plain=Layer(Layer(raw,profile.Key2,profile.IV,true),profile.Key1,profile.IV,true);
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
