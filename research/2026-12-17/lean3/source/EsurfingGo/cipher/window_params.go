// Adapted from BadGhost520/ESurfingClient-CVersion win_zsm.c (Apache-2.0).
// Modified for Go: strict bounds checks, bounded decompression, no native-code execution.
package cipher

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/ulikunitz/xz/lzma"
	"io"
)

func windowParams(data []byte) ([]byte, []byte, error) {
	if len(data) < 15 {
		return nil, nil, fmt.Errorf("数据长度不足")
	}
	off := 3
	for i := 0; i < 2; i++ {
		if off >= len(data) {
			return nil, nil, fmt.Errorf("容器头不完整")
		}
		n := int(data[off])
		off++
		if n > len(data)-off {
			return nil, nil, fmt.Errorf("容器字符串越界")
		}
		off += n
	}
	if len(data)-off < 17 {
		return nil, nil, fmt.Errorf("算法容器不完整")
	}
	props := data[off : off+5]
	packed := binary.LittleEndian.Uint32(data[off+5 : off+9])
	size := int(packed & 0x0fffffff)
	if packed>>28 != 2 || size <= 0 || size > 128*1024 {
		return nil, nil, fmt.Errorf("算法容器版本不兼容")
	}
	if props[0] >= 225 || props[0]%9+props[0]/9%5 > 4 || binary.LittleEndian.Uint32(props[1:]) > 16*1024*1024 {
		return nil, nil, fmt.Errorf("算法字典过大")
	}
	encrypted := append([]byte(nil), data[off+9:]...)
	defer clear(encrypted)
	if len(encrypted) == 0 || len(encrypted)%8 != 0 {
		return nil, nil, fmt.Errorf("容器块长度无效")
	}
	key := []byte("|iKFMm;FZjI6oItGmvm536xR8MJ-5C89")
	for i := 0; i < len(encrypted); i += 8 {
		decryptWindowsTEA(key[:16], encrypted[i:i+8])
		decryptWindowsTEA(key[16:], encrypted[i:i+8])
	}
	pad := int(encrypted[len(encrypted)-1])
	if pad > len(encrypted) || pad > 8 {
		return nil, nil, fmt.Errorf("容器填充无效")
	}
	header := make([]byte, 13)
	copy(header, props)
	binary.LittleEndian.PutUint64(header[5:], uint64(size))
	reader, err := lzma.NewReader(io.MultiReader(bytes.NewReader(header), bytes.NewReader(encrypted[:len(encrypted)-pad])))
	if err != nil {
		return nil, nil, fmt.Errorf("无法初始化算法解压")
	}
	pe, err := io.ReadAll(io.LimitReader(reader, int64(size)+1))
	if err != nil || len(pe) != size {
		return nil, nil, fmt.Errorf("算法解压失败")
	}
	defer clear(pe)
	return windowsKeyWindow(pe)
}
func decryptWindowsTEA(key, block []byte) {
	var k [4]uint32
	for i := range k {
		k[i] = binary.LittleEndian.Uint32(key[i*4:])
	}
	v0 := binary.LittleEndian.Uint32(block)
	v1 := binary.LittleEndian.Uint32(block[4:])
	sum := uint32(0xc6ef3720)
	for i := 0; i < 32; i++ {
		v1 -= ((v0 << 4) ^ (v0 >> 5)) + (k[(sum>>11)&3] + (v0 ^ sum))
		sum += 0x61c88647
		v0 -= k[sum&3] + (v1 ^ sum) + ((v1 << 4) ^ (v1 >> 5))
	}
	binary.LittleEndian.PutUint32(block, v0)
	binary.LittleEndian.PutUint32(block[4:], v1)
}

type peSection struct {
	va, vsize, raw, size int
	text                 bool
}

func windowsKeyWindow(pe []byte) ([]byte, []byte, error) {
	if len(pe) < 64 || string(pe[:2]) != "MZ" {
		return nil, nil, fmt.Errorf("算法不是 Windows 格式")
	}
	p := int(binary.LittleEndian.Uint32(pe[60:]))
	if p < 0 || p > len(pe)-24 || string(pe[p:p+4]) != "PE\x00\x00" {
		return nil, nil, fmt.Errorf("算法文件头无效")
	}
	n := int(binary.LittleEndian.Uint16(pe[p+6:]))
	opt := int(binary.LittleEndian.Uint16(pe[p+20:]))
	s := p + 24 + opt
	if opt < 32 || s > len(pe) || n > 16 || s+n*40 > len(pe) {
		return nil, nil, fmt.Errorf("算法节表无效")
	}
	base := binary.LittleEndian.Uint32(pe[p+52:])
	sections := []peSection{}
	for i := 0; i < n; i++ {
		o := s + i*40
		sec := peSection{va: int(binary.LittleEndian.Uint32(pe[o+12:])), vsize: int(binary.LittleEndian.Uint32(pe[o+8:])), raw: int(binary.LittleEndian.Uint32(pe[o+20:])), size: int(binary.LittleEndian.Uint32(pe[o+16:])), text: bytes.HasPrefix(pe[o:o+8], []byte(".text"))}
		if sec.raw < 0 || sec.raw > len(pe) || sec.size < 0 || sec.size > len(pe)-sec.raw {
			continue
		}
		sections = append(sections, sec)
	}
	for _, sec := range sections {
		if !sec.text {
			continue
		}
		t := pe[sec.raw : sec.raw+sec.size]
		for i := 0; i+5 <= len(t); i++ {
			if t[i] != 0xa0 {
				continue
			}
			addr := binary.LittleEndian.Uint32(t[i+1:])
			if addr < base {
				continue
			}
			rva := int(addr - base)
			for _, candidate := range sections {
				if rva < candidate.va || rva-candidate.va >= candidate.vsize {
					continue
				}
				offset := candidate.raw + rva - candidate.va
				w := offset - 255
				if w < candidate.raw || offset >= candidate.raw+candidate.size || w > len(pe)-256 {
					continue
				}
				b := pe[w : w+256]
				kl, il, ko := int(b[251]), int(b[249]), int(b[254])
				if (kl != 16 && kl != 24 && kl != 32 && kl != 48) || (il != 0 && il != 8 && il != 16) || ko+kl+il > 256 {
					continue
				}
				return append([]byte(nil), b[ko:ko+kl]...), append([]byte(nil), b[ko+kl:ko+kl+il]...), nil
			}
		}
	}
	return nil, nil, fmt.Errorf("未找到动态算法参数")
}

// Upstream 5a60652 DialerTicket.c exclusion list limits candidate parsing.
// Membership does not identify a cipher. Require a decrypted ticket before login.
var windowsCandidates = map[string]bool{
	"014AC5DB-0B7C-4F05-B21E-55C2535B3A01": true,
	"04DB9EC7-155A-4482-B6A4-1F37A3B905A4": true,
	"054DDD03-911E-49F5-89D6-EFBF5055FBFF": true,
	"083B005A-7ACA-419A-AC00-6929C0AADB55": true,
	"08BDB042-5D25-4397-875F-357E9F7700C8": true,
	"10FD0A56-0044-45F0-A342-7CE242B1A427": true,
	"14D50A01-FB30-4ED0-B287-96286E3091C1": true,
	"14F3C2A4-19E9-4C4D-A5C1-E5A316C884F0": true,
	"1B652785-1153-4741-8A1C-2D9E752BE0E5": true,
	"2C2C4070-6644-4E84-BDBD-1760A2DA875C": true,
	"2E86DCEE-4E28-4AC2-A3FB-19F68115141E": true,
	"32C8C121-2467-42C4-A09D-1B0BA754D18F": true,
	"37620C35-7A97-4A4F-9EF3-822DD38FE211": true,
	"376412D4-ACA3-4452-8A79-4589B3817760": true,
	"3FBF4B5E-972D-43EF-A454-46E6BE15B329": true,
	"42184E84-A844-486E-83C3-4CB9FD874D67": true,
	"52271930-386B-4EC7-B5E9-7DEF7C1C11A8": true,
	"578FDB96-AF47-461D-AC36-D08EADF10130": true,
	"58FD3FCA-C8BC-4547-9DA5-6FAEE884F26E": true,
	"6B4D085A-17D5-4404-94BE-FD5FED11007F": true,
	"6BB82AD9-D331-4BE8-BC52-C1F56E351C1C": true,
	"6DF91D90-3324-4064-BBA8-EFF3820BDF1E": true,
	"70CDBBAB-C9C9-49DE-A8D9-068579EAFFD0": true,
	"76C9B8BC-FCAA-445A-93CC-D22B9413159D": true,
	"76CD0763-8C5F-49B0-85CD-549BB32886A2": true,
	"78AD4214-E71F-421A-A13B-C65EC32890C3": true,
	"79F1CC4F-A213-4DE0-AAED-A276D2E1F21F": true,
	"7DE2123D-3868-4D5E-86A1-687FE2683476": true,
	"7F224CA8-0DF5-47C6-9195-2D335E31D882": true,
	"895E36A7-0175-4EF2-A00D-7F3482D70D72": true,
	"9E6620CB-628D-49CA-80DD-9E6BCA401A31": true,
	"A1DFF4B8-770B-4EB3-9F79-719F2196E315": true,
	"A7BBDBD5-DB4C-46A8-91E8-E4C8003C8CDD": true,
	"ABA03E9C-E7E3-4AD0-94F9-4224DAA975C4": true,
	"AF69A651-96D0-4B88-B388-644CB6822159": true,
	"BFAC1582-AA39-4CBC-AD0E-6D37ACDA369B": true,
	"C8E20AA2-0254-4C36-ACF1-EF4779934D08": true,
	"CAC870CA-C03D-475A-8CB0-F4E9C80B9153": true,
	"DF011932-AFC2-447D-948D-A21EFA7411B8": true,
	"DF4FF2CD-3387-4377-9A91-E90E05081073": true,
	"DF92372F-EF9B-44FC-ABB4-EC5625DE60B6": true,
	"E2BC8BAC-D7E0-4DAD-9400-789C63D6A0DC": true,
	"E51E14F1-BCB1-45F4-8FF6-3992CA3FCD05": true,
	"E9747EF1-6849-4F87-957B-3B93E6A90393": true,
	"EA85A478-CDD9-483C-98C4-4CEE1347C9B9": true,
	"F1D8F312-EADC-4803-9B47-9C7684B2156F": true,
	"F6B5CFB0-17FD-453C-9791-B2887E2C9859": true,
	"FE8F87FC-726F-4303-B15D-88A9F5B63174": true,
	"FEE5E4DA-50A0-4ECD-8392-92E09CB1B775": true,
	"FF5F345F-B580-43DF-9ED3-D92FAE586133": true,
}

func WindowsCandidate(id string, data []byte) (Cipher, error) {
	if !windowsCandidates[id] || len(data) < 122 || len(data) > 128*1024 || string(data[:3]) != "001" || data[3] != 64 || data[68] != 36 || !bytes.EqualFold(data[69:105], []byte(id)) {
		return nil, fmt.Errorf("unsupported container")
	}
	k, iv, e := windowParams(data)
	if e != nil {
		return nil, e
	}
	if len(k) == 48 {
		switch len(iv) {
		case 0:
			return NewDESECBSix(k), nil
		case 8:
			return NewDESedeDoubleCBCAndroid(k, iv), nil
		}
	}
	clear(k)
	clear(iv)
	return nil, fmt.Errorf("unsupported parameters")
}
