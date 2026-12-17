package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

const directory = "Lunagi-Single"

type disk struct {
	path, history, owner, day string
	machine                   bool
	drops, recovers           int
}

func dpapi(input []byte, protect, machine bool) ([]byte, error) {
	if len(input) == 0 || len(input) > 128<<10 {
		return nil, errors.New("invalid settings")
	}
	b := windows.DataBlob{Size: uint32(len(input)), Data: &input[0]}
	var result windows.DataBlob
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN)
	var err error
	if protect {
		if machine {
			flags |= windows.CRYPTPROTECT_LOCAL_MACHINE
		}
		err = windows.CryptProtectData(&b, nil, nil, 0, nil, flags, &result)
	} else {
		err = windows.CryptUnprotectData(&b, nil, nil, 0, nil, flags, &result)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(result.Data)))
	raw := unsafe.Slice(result.Data, int(result.Size))
	defer clear(raw)
	return append([]byte(nil), raw...), nil
}
func newDisk(machine bool) (*disk, error) {
	id := windows.FOLDERID_LocalAppData
	if machine {
		id = windows.FOLDERID_ProgramData
	}
	base, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(base, directory)
	d := &disk{path: filepath.Join(root, "settings.dat"), history: root, machine: machine}
	if machine {
		id, err := os.ReadFile(filepath.Join(root, "bin", "owner.sid"))
		if err != nil {
			return nil, err
		}
		sid, err := windows.StringToSid(strings.TrimSpace(string(id)))
		if err != nil {
			return nil, err
		}
		d.owner = sid.String()
		d.path = filepath.Join(root, "data", "settings.dat")
		d.history = filepath.Join(root, "Diagnostics")
	} else {
		tok, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return nil, err
		}
		d.owner = tok.User.Sid.String()
		if err := os.MkdirAll(root, 0700); err != nil {
			return nil, err
		}
	}
	return d, nil
}
func (d *disk) read() (profile, error) {
	f, err := os.Open(d.path)
	if !d.machine && os.IsNotExist(err) {
		return profile{settings: settings{OwnerSid: d.owner, route: route{Portal: "http://121.8.177.212:7001/index.cgi"}}}, nil
	}
	if err != nil {
		return profile{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 128<<10+1))
	if err != nil {
		return profile{}, err
	}
	plain, err := dpapi(b, false, d.machine)
	if err != nil {
		return profile{}, err
	}
	defer clear(plain)
	var p profile
	if json.Unmarshal(plain, &p) != nil || p.OwnerSid != d.owner || !p.route.valid() {
		return profile{}, errors.New("profile invalid")
	}
	p.normalizeRoute()
	return p, nil
}

// Ciphertext only. Write-through atomic replacement in the same ACL-protected directory.
func writeProtected(path string, value any, machine bool) error {
	plain, err := json.Marshal(value)
	if err != nil {
		return err
	}
	defer clear(plain)
	raw, err := dpapi(plain, true, machine)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".lunagi-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	src, _ := windows.UTF16PtrFromString(f.Name())
	dst, _ := windows.UTF16PtrFromString(path)
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func (d *disk) write(p profile) error { return writeProtected(d.path, p, d.machine) }
func (d *disk) remember(r route) {
	_ = writeProtected(filepath.Join(d.history, "route.dat"), r, d.machine)
}
func (d *disk) count(line string) {
	if strings.HasPrefix(line, "#rollover-counts ") {
		var drops, recs int
		if _, err := fmt.Sscanf(line, "#rollover-counts %d %d", &drops, &recs); err == nil && drops >= 0 && recs >= 0 {
			d.drops = drops
			d.recovers = recs
		}
		return
	}
	if strings.HasSuffix(line, "连接中断") {
		d.drops++
	}
	if strings.Contains(line, "自动恢复 · ") {
		d.recovers++
	}
}
func (d *disk) today() string {
	now := time.Now()
	day := now.Format("20060102")
	name := filepath.Join(d.history, "events-"+day+".txt")
	if day == d.day {
		return name
	}
	d.day = day
	d.drops, d.recovers = 0, 0
	names, _ := filepath.Glob(filepath.Join(d.history, "events-????????.txt"))
	for _, p := range names {
		s := filepath.Base(p)[7:15]
		if _, err := time.Parse("20060102", s); err == nil && s < now.AddDate(0, 0, -13).Format("20060102") {
			_ = os.Remove(p)
			_ = os.Remove(p + ".1")
		}
	}
	if f, err := os.Open(name); err == nil {
		defer f.Close()
		r := bufio.NewScanner(f)
		for r.Scan() {
			d.count(r.Text())
		}
	}
	return name
}
func (d *disk) log(line string) {
	target := d.today()
	stamp := time.Now().Format(displayTime) + "   " + line + "\r\n"
	if len(stamp) > 4096 {
		return
	}
	if st, e := os.Stat(target); e == nil && st.Size()+int64(len(stamp)) > diagnosticLimit {
		prev := target + ".1"
		_ = os.Remove(prev)
		if os.Rename(target, prev) != nil {
			return
		}
		if os.WriteFile(target, []byte(fmt.Sprintf("#rollover-counts %d %d\r\n", d.drops, d.recovers)), 0600) != nil {
			return
		}
	}
	d.count(line)
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = io.WriteString(f, stamp)
}
func (d *disk) totals() (int, int) { d.today(); return d.drops, d.recovers }
