using System;
using System.IO;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Drawing.Imaging;
class MakeIcon {
    static Bitmap Draw(int n){
        var b=new Bitmap(n,n);
        using(var g=Graphics.FromImage(b)){
            g.SmoothingMode=SmoothingMode.AntiAlias;
            g.ScaleTransform(n/256f,n/256f);
            using(var path=new GraphicsPath()){
                path.AddArc(5,5,115,115,180,90);path.AddArc(136,5,115,115,270,90);
                path.AddArc(136,136,115,115,0,90);path.AddArc(5,136,115,115,90,90);path.CloseFigure();
                using(var sky=new LinearGradientBrush(new Rectangle(0,0,256,256),Color.FromArgb(99,89,248),Color.FromArgb(37,41,141),60f))g.FillPath(sky,path);
            }
            using(var moon=new GraphicsPath()){
                moon.AddBezier(117,34,20,62,78,204,193,127);
                moon.AddBezier(193,127,127,149,83,78,117,34);
                g.FillPath(Brushes.White,moon);
            }
            using(var star=new GraphicsPath()){
                star.AddBezier(176,39,179,59,183,63,202,66);
                star.AddBezier(202,66,183,69,179,73,176,93);
                star.AddBezier(176,93,173,73,169,69,150,66);
                star.AddBezier(150,66,169,63,173,59,176,39);
                g.FillPath(Brushes.White,star);
            }
            for(int i=0;i<2;i++)using(var wave=new GraphicsPath()){
                wave.AddBezier(34,183,97,129,149,211,222,163);
                wave.AddBezier(222,163,162,232,104,151,34,183);
                g.FillPath(i==0?Brushes.White:Brushes.Lavender,wave);
                g.TranslateTransform(28,58);g.ScaleTransform(.78f,.82f);
            }
        }
        return b;
    }
    static void Main(){
        int[] sizes={16,20,24,32,40,48,64,128,256};
        using(var w=new BinaryWriter(File.Create("Lunagi.ico"))){
            w.Write((short)0);w.Write((short)1);w.Write((short)sizes.Length);
            var offset=6+sizes.Length*16;
            foreach(int n in sizes)using(var bmp=Draw(n*4))using(var dst=new Bitmap(n,n))using(var ms=new MemoryStream()){
                using(var g=Graphics.FromImage(dst)){g.InterpolationMode=InterpolationMode.HighQualityBicubic;g.DrawImage(bmp,0,0,n,n);}
                dst.Save(ms,ImageFormat.Png);
                if(n==256)File.WriteAllBytes("Mark.png",ms.ToArray());
                w.Write((byte)n);w.Write((byte)n);w.Write((short)0);w.Write((short)1);w.Write((short)32);w.Write((int)ms.Length);w.Write(offset);
                long pos=w.BaseStream.Position;w.BaseStream.Position=offset;w.Write(ms.ToArray());offset+=(int)ms.Length;w.BaseStream.Position=pos;
            }
        }
    }
}
