using System;
using System.Linq;
using System.Drawing;
internal sealed partial class MainWindow {
    static double Channel(int v){
        double x=v/255.0;
        return x<=.04045?x/12.92:Math.Pow((x+.055)/1.055,2.4);
    }
    static double WhiteContrast(Color c){
        return 1.05/(.05+.2126*Channel(c.R)+.7152*Channel(c.G)+.0722*Channel(c.B));
    }
    static Color Mix(Color a,Color b,double t){
        return Color.FromArgb((int)Math.Round(a.R*(1-t)+b.R*t),(int)Math.Round(a.G*(1-t)+b.G*t),(int)Math.Round(a.B*(1-t)+b.B*t));
    }
    const int SampleSize=128;
    static Color Accent(byte[] bgra){
        // Vote for hue families using chroma. Ignore highlights and shadows.
        var votes=new double[36];var count=0;
        for(int y=3;y<SampleSize;y+=6)for(int x=3;x<SampleSize;x+=6){
            int i=(y*SampleSize+x)*4;
            var p=Color.FromArgb(bgra[i+2],bgra[i+1],bgra[i]);
            int spread=Math.Max(p.R,Math.Max(p.B,p.G))-Math.Min(p.R,Math.Min(p.B,p.G));
            if(spread<18||p.GetBrightness()<.12||p.GetBrightness()>.91)continue;
            int h=(int)((p.GetHue()+5)/10)%36;
            double weight=Math.Pow(spread/100.0,1.6)*(y<SampleSize*.43?1:4);
            votes[h]+=weight;votes[(h+35)%36]+=.55*weight;votes[(h+1)%36]+=.55*weight;count++;
        }
        if(count<40)return Color.FromArgb(0,107,108);
        double hue=Array.IndexOf(votes,votes.Max())/6.0;
        double a=1-Math.Abs(hue%2-1);
        double[][] sectors={new[]{1d,a,0},new[]{a,1d,0},new[]{0d,1,a},new[]{0d,a,1},new[]{a,0,1d},new[]{1d,0,a}};
        int[] rgb=sectors[(int)hue].Select(v=>(int)(32+v*171)).ToArray();
        var tone=Color.FromArgb(rgb[0],rgb[1],rgb[2]);
        while(WhiteContrast(tone)<5.15)tone=Mix(tone,Color.Black,.045);
        return tone;
    }
}
