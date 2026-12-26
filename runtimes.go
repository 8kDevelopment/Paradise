package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// engineFile is one of the makers' files the engine loads: its name beside the engine, its SHA-256,
// and its place in the maker's download.
type engineFile struct{ Name, SHA, From string }

// engineSet is a set of files from one maker, in one archive or as single files under Base.
type engineSet struct {
	ID, Label, Folder, Archive, ArchiveSHA, Base string
	Files                                        []engineFile
}

// engineSets has the same files and checksums as the engine's own tools/get-runtimes.ps1. A test compares them.
var engineSets = []engineSet{
	{"D3D12", "Microsoft Direct3D 12 Agility SDK 1.620.2", "D3D12", "https://api.nuget.org/v3-flatcontainer/microsoft.direct3d.d3d12/1.620.2/microsoft.direct3d.d3d12.1.620.2.nupkg", "70489669c2bbeaf318b62d72b0ac3e753d521387bfc848c9763791c4e920bfcc", "", []engineFile{
		{"D3D12Core.dll", "70a6d47d335b4a15180544c01a35b84474522a369dc582d85fe057313a3aeaa0", "build/native/bin/x64/D3D12Core.dll"},
		{"LICENSE.txt", "c30b054818f141f016901bbb6260069bed3bdb0ee30bbad52f389258ec1a50af", "LICENSE.txt"},
		{"LICENSE-CODE.txt", "903df5512f7d02609fed0c780a9b704f5a3eeb6e4d84ebe42a29845c81899a3c", "LICENSE-CODE.txt"},
	}},
	{"XeSS", "Intel XeSS SDK 3.0.2", "xess", "https://github.com/intel/xess/releases/download/v3.0.2/XeSS_SDK_3.0.2.zip", "88b8a373f30e33f3558a77a93e634f11b8132fc3047ea1a8edeead32b8471990", "", []engineFile{
		{"libxess.dll", "251659dd84a3e84de67c886a4186e01f3eca49b00641906fe38bb6b807e5d5b7", "bin/libxess.dll"},
		{"libxess_fg.dll", "ec5e0c65e075570c6ede72618bb666d0be0c2e10b2ea9762c0fe8cb8e375ab27", "bin/libxess_fg.dll"},
		{"libxell.dll", "d2030dcd694fda8f2ec7e044b13e6db8f0b56d4ba9113a5efad334e3f3ded8c7", "bin/libxell.dll"},
		{"LICENSE.txt", "784be42c39a4a4d03cf85d88e15e59d75828fca773ce45b8dbfffbd7eaf208df", "LICENSE.txt"},
	}},
	{"SDL3", "SDL3 3.4.20", "", "https://github.com/libsdl-org/SDL/releases/download/release-3.4.20/SDL3-3.4.20-win32-x64.zip", "368bed8b24e44ad9ea372990814f2343fcfb9e468abb7f8f4a3bc146c7304752", "", []engineFile{
		{"SDL3.dll", "66844f10251cc1c10619ed5d8e4e3224f564900ee6d69ba87d63de782addae40", "SDL3.dll"},
		{"sdl3-license.txt", "1c040b8271b37e5076359f8fd54240e371114112924d2df81ef87c7d6a1dfdfd", "LICENSE.txt"},
	}},
	{"FSR", "AMD FidelityFX SDK 2.4.0", "fsr", "", "", "https://github.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/raw/7539ae8b6568ad29ed78a753404351daf3b5cca7/Kits/FidelityFX", []engineFile{
		{"amd_fidelityfx_loader_dx12.dll", "e2191d3c0828be45eb8affd4e3ec0378f2293adc345b772a7170edcf3b021ecb", "signedbin/amd_fidelityfx_loader_dx12.dll"},
		{"amd_fidelityfx_upscaler_dx12.dll", "aad4fccccb29084a655f9a4f9f613bd22c8c03fb4a0f8840148cc6543b4ccace", "signedbin/amd_fidelityfx_upscaler_dx12.dll"},
		{"amd_fidelityfx_framegeneration_dx12.dll", "e6843252f58b0341a0d80f6a20bc0d840643ee95bc48c22cac08745344577bb6", "signedbin/amd_fidelityfx_framegeneration_dx12.dll"},
		{"LICENSE.md", "32357259b965d6a8001e9e508ba60eda6034027c5923a7d226ffbaff813c2bfb", "docs/license.md"},
	}},
	{"DLSS", "NVIDIA DLSS 310.9.16", "dlss", "", "", "https://github.com/NVIDIA/DLSS/raw/9981c6350dc58c0ce21f024fd65e31e851c31689", []engineFile{
		{"nvngx_dlss.dll", "d00b5b0ab29c3ca101b70c3a5ecb3a01b7ef33766a3383a28a18623083e6123e", "lib/Windows_x86_64/rel/nvngx_dlss.dll"},
		{"LICENSE.txt", "d4216e39ebef5f9b50a6712ebb37beeb5379862a67733a9999c651f21592aaf0", "LICENSE.txt"},
	}},
	{"DLSSRR", "NVIDIA DLSS Ray Reconstruction 310.9.16", "dlss", "", "", "https://github.com/NVIDIA/DLSS/raw/9981c6350dc58c0ce21f024fd65e31e851c31689/lib/Windows_x86_64/rel", []engineFile{
		{"nvngx_dlssd.dll", "b49435ae346f227feafe7bbe937d88277ea0ee7323975ec06488f377fdb46cee", "nvngx_dlssd.dll"},
	}},
	{"Streamline", "NVIDIA Streamline 2.14.16", "streamline", "https://github.com/NVIDIA-RTX/Streamline/releases/download/v2.14.16/streamline-sdk-v2.14.16.zip", "32041e51db0cab709a271b72a352281b690c2abbd669a827809401a5dd23956b", "", []engineFile{
		{"sl.interposer.dll", "b1d7395aebd7b9722841d64dcf7433680020b6a8e421f851c16d5ba0c2182edf", "bin/x64/sl.interposer.dll"},
		{"sl.common.dll", "38eea3b4209afc455636ea372b5933d65fcc13becec6c84d101dcfc4d8648f75", "bin/x64/sl.common.dll"},
		{"sl.dlss_g.dll", "3ed9538df724993bea8a050195a6a78b9c8c8a566d5b05ade477aab3c390e90f", "bin/x64/sl.dlss_g.dll"},
		{"sl.reflex.dll", "443577e869352436ff7ec8f4d9c90418d3e95368436ce219261e0f4f07a38122", "bin/x64/sl.reflex.dll"},
		{"sl.pcl.dll", "5698c38e722318681f215c9fe68e45b9bedd51378acc699d8eee26e961e57770", "bin/x64/sl.pcl.dll"},
		{"nvngx_dlssg.dll", "8d59d49b36410dd6b62fef2503a5871d347415bd85d943fa0848563a95dd50c7", "bin/x64/nvngx_dlssg.dll"},
		{"license.txt", "7b6f23e7d6f3ad6292f9308d2b42cdc3d82ae4e9b2abb55f230279d83bedd43d", "license.txt"},
		{"3rd-party-licenses.md", "cb251639994465f31d2178c16acedf1ff4f9cef1c370a09782ed36d4c86c1dca", "3rd-party-licenses.md"},
		{"nvngx_dlss.license.txt", "3027f23ca5a46dd9cb8183fbd522983a86f64d7daac5982912bf9f214671f294", "bin/x64/nvngx_dlss.license.txt"},
		{"reflex.license.txt", "ebf83c07fb3b2939908c3795d887afde3161c89a28ba391724efc784ce1bdabe", "bin/x64/reflex.license.txt"},
	}},
}

// mirrors are second addresses of the same file. Its checksum decides, not the address.
var mirrors = map[string]string{
	engineSets[0].Archive: "https://www.nuget.org/api/v2/package/Microsoft.Direct3D.D3D12/1.620.2",
}

const maxRuntime = 1 << 30

// getter brings the makers' files next to an engine.
type getter struct {
	dir    string                                   // the engine's folder
	check  bool                                     // compare every file with its checksum, not only look for missing ones
	have   []string                                 // other folders that may hold the same files: engines, and the player's downloads
	routes []func(url, dst string, max int64) error // ways to download, tried in turn
	say    func(string)                             // progress
	log    func(string)                             // details for support
}

// problem is a set that could not be completed.
type problem struct {
	Set engineSet
	Err error
}

func usable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && (st.Size() > 100<<10 || st.Size() > 0 && !strings.EqualFold(filepath.Ext(p), ".dll"))
}

func same(p, sha string) bool {
	got, err := fileSHA(p)
	return err == nil && strings.EqualFold(got, sha)
}

// all completes the sets named in ids. One that fails does not stop the others.
func (g getter) all(ids string) (bad []problem) {
	want := strings.Split(ids, ",")
	for _, s := range engineSets {
		if !slices.Contains(want, s.ID) {
			continue
		}
		if err := g.set(s); err != nil {
			g.log(s.Label + ": " + err.Error())
			bad = append(bad, problem{s, err})
		}
	}
	return bad
}

func (g getter) set(s engineSet) error {
	folder := filepath.Join(g.dir, s.Folder)
	var missing []engineFile
	for _, f := range s.Files {
		p := filepath.Join(folder, filepath.FromSlash(f.Name))
		if g.check && !same(p, f.SHA) || !g.check && !usable(p) {
			missing = append(missing, f)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return placeError(folder, err)
	}
	// Files another engine on this PC already has are only copied.
	missing = slices.DeleteFunc(missing, func(f engineFile) bool {
		for _, d := range g.have {
			from := filepath.Join(d, s.Folder, filepath.FromSlash(f.Name))
			if to := filepath.Join(folder, filepath.FromSlash(f.Name)); !strings.EqualFold(from, to) && same(from, f.SHA) && place(from, to) == nil {
				return true
			}
		}
		return false
	})
	if len(missing) == 0 {
		return nil
	}
	tmp, err := os.MkdirTemp("", "paradise-files-")
	if err != nil { // no usable temporary folder
		if tmp, err = os.MkdirTemp(g.dir, "paradise-files-"); err != nil {
			return placeError(g.dir, err)
		}
	}
	defer os.RemoveAll(tmp)
	if s.Archive != "" {
		z := g.saved(s)
		if z == "" {
			z = filepath.Join(tmp, "archive")
			if err := g.get(s.Label, s.Archive, z, s.ArchiveSHA); err != nil {
				return err
			}
		}
		if err := unpack(z, tmp, missing); err != nil {
			return err
		}
	} else {
		for i, f := range missing {
			if err := g.get(s.Label, s.Base+"/"+f.From, filepath.Join(tmp, fmt.Sprint(i)), f.SHA); err != nil {
				return err
			}
		}
	}
	for i, f := range missing {
		from, to := filepath.Join(tmp, fmt.Sprint(i)), filepath.Join(folder, filepath.FromSlash(f.Name))
		if !same(from, f.SHA) {
			return errors.New("a downloaded file changed on this PC. An antivirus program may have blocked it")
		}
		if err := place(from, to); err != nil {
			return placeError(folder, err)
		}
	}
	return nil
}

// saved finds the maker's archive when the player downloaded it in a browser.
func (g getter) saved(s engineSet) string {
	name := path.Base(s.Archive)
	ext := path.Ext(name)
	for _, d := range g.have {
		list, _ := os.ReadDir(d)
		for _, e := range list { // browsers add (1) to a second copy, and some name a .nupkg .zip
			n := strings.ToLower(e.Name())
			if e.Type().IsRegular() && strings.HasPrefix(n, strings.ToLower(strings.TrimSuffix(name, ext))) && (strings.HasSuffix(n, ext) || strings.HasSuffix(n, ".zip")) {
				if p := filepath.Join(d, e.Name()); same(p, s.ArchiveSHA) {
					return p
				}
			}
		}
	}
	return ""
}

// get downloads url to dst by every route until its checksum is right.
func (g getter) get(label, url, dst, sha string) error {
	urls := []string{url}
	if m := mirrors[url]; m != "" {
		urls = append(urls, m)
	}
	var first error
	for _, u := range urls {
		for i, r := range g.routes {
			os.Remove(dst)
			stop := g.watch(label, dst)
			err := r(u, dst, maxRuntime)
			stop()
			if err == nil && !same(dst, sha) {
				err = errors.New("the download arrived damaged. An antivirus program or the network may have changed it")
			}
			if err == nil {
				return nil
			}
			g.log(fmt.Sprintf("%s, way %d: %v", u, i+1, err))
			if first == nil {
				first = err
			}
		}
	}
	return first
}

// watch shows how much of a file has arrived. The returned function ends it.
func (g getter) watch(label, p string) (stop func()) {
	g.say("Downloading " + label + "…")
	quit, over := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		for {
			select {
			case <-quit:
				return
			case <-time.After(time.Second):
				if st, err := os.Stat(p); err == nil && st.Size() >= 1<<20 {
					g.say(fmt.Sprintf("Downloading %s, %d MB so far…", label, st.Size()>>20))
				}
			}
		}
	}()
	return func() { close(quit); <-over }
}

// unpack writes files[i] of the archive z to dir/i.
func unpack(z, dir string, files []engineFile) error {
	r, err := zip.OpenReader(z)
	if err != nil {
		return errors.New("the download could not be opened. An antivirus program may have blocked it")
	}
	defer r.Close()
	for i, f := range files {
		k := slices.IndexFunc(r.File, func(x *zip.File) bool { return x.Name == f.From })
		if k < 0 {
			return errors.New(f.Name + " is not in the download")
		}
		in, err := r.File[k].Open()
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(dir, fmt.Sprint(i)))
		if err == nil {
			_, err = io.Copy(out, io.LimitReader(in, maxRuntime))
			if c := out.Close(); err == nil {
				err = c
			}
		}
		in.Close()
		if err != nil {
			return placeError(dir, err)
		}
	}
	return nil
}

// place copies a file next to its target and swaps it in, so a stop halfway leaves no broken file.
func place(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	part := to + ".part"
	defer os.Remove(part)
	out, err := os.Create(part)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if c := out.Close(); err == nil {
		err = c
	}
	if err != nil {
		return err
	}
	return os.Rename(part, to)
}

// placeError says in plain words why a file could not be written.
func placeError(dir string, err error) error {
	switch s := strings.ToLower(err.Error()); {
	case strings.Contains(s, "being used by another process"):
		return errors.New("a file is in use. Close the game and other launchers")
	case errors.Is(err, os.ErrPermission):
		return errors.New("Windows does not let Paradise write to " + dir + ". Close the game and other launchers. If it stays, move the engine's folder to a place such as C:\\Games, or allow Paradise in your antivirus program")
	case strings.Contains(s, "not enough space"), strings.Contains(s, "no space"):
		return errors.New("the drive is full")
	}
	return err
}

// curlError explains curl's exit code.
func curlError(code int) error {
	s := map[int]string{
		5: "the proxy set in Windows was not found", 6: "the site was not found. Check your internet connection or DNS",
		7: "the site did not answer. A firewall or VPN may block it", 22: "the site is busy or refused the download",
		23: "the file could not be saved. The drive may be full, or an antivirus program blocked it",
		28: "the download was too slow and stopped", 35: "a secure connection was not possible. An antivirus program or a VPN may be in the way",
		56: "the connection broke off", 60: "the secure connection was not trusted. Check the date and time of your PC, or your antivirus program",
	}[code]
	if s == "" {
		s = "the download failed"
	}
	return fmt.Errorf("%s (code %d)", s, code)
}
