using System;
using System.IO;
using System.Text;

class Vectors {
    static byte[] Bytes(string text) {
        byte[] data=new byte[text.Length/2];
        for(int i=0;i<data.Length;i++) data[i]=Convert.ToByte(text.Substring(2*i,2),16);
        return data;
    }
    static void Check(bool ok,string name) { if(!ok) throw new Exception(name); }
    static void Main() {
        // NIST SP 800-38A, F.2.1 and F.2.2. Wire adds a 16-byte prefix.
        byte[] k=Bytes("2b7e151628aed2a6abf7158809cf4f3c");
        string iv="000102030405060708090a0b0c0d0e0f";
        string plain="6bc1bee22e409f96e93d7e117393172a"+"ae2d8a571e03ac9c9eb76fac45af8e51"+
                     "30c81c46a35ce411e5fbc1191a0a52ef"+"f69f2445df4f9b17ad2b417be66c3710";
        string cipher="7649abac8119b246cee98e9b12e9197d"+"5086cb9b507219ee95db113a917678b2"+
                      "73bed6b8e3c1743b7116e69e22229516"+"3ff1caa1681fac09120eca307586e1a7";
        Check(Equal(Wire.Layer(Bytes(plain),k,Bytes(iv),false),Bytes(iv+cipher)),"NIST encrypt");
        Check(Equal(Wire.Layer(Bytes(iv+cipher),k,Bytes(iv),true),Bytes(plain)),"NIST decrypt");
        Console.WriteLine("PASS NIST SP 800-38A F.2.1/F.2.2 AES-128-CBC, 4 blocks");
        int[] counts=new int[2];
        foreach(string line in File.ReadAllLines("tests/vectors.tsv",Encoding.UTF8)) {
            string[] f=line.Split('\t');
            int i=Int32.Parse(f[0]);
            Profile profile=i==0?Profile.Legacy:Profile.Windows;
            Check(Wire.Seal(profile,f[1])==f[2].ToUpperInvariant(),"C encryption "+i+" "+counts[i]);
            Check(Wire.Open(profile,f[2])==f[1],"C decryption");
            counts[i]++;
        }
        Check(counts[0]==6 && counts[1]==6,"coverage");
        Console.WriteLine("PASS 12 C-reference vectors, both directions");
        string id="DF4FF2CD-3387-4377-9A91-E90E05081073";
        byte[] observed=Encoding.ASCII.GetBytes("001"+(char)64+new string('X',64)+(char)36+id);
        Check(Wire.Resolve(observed)==null,"unknown profile");
        Check(Wire.Resolve(Encoding.ASCII.GetBytes("001$"+Profile.Legacy.Id+"$"+Profile.Windows.Id))==null,"ambiguous");
        Console.WriteLine("PASS unsupported and ambiguous profiles rejected");
    }
    static bool Equal(byte[] a,byte[] b) {return Convert.ToBase64String(a)==Convert.ToBase64String(b);}
}
