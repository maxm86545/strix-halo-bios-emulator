package firmware

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

const FlashSize = 32 << 20

const (
	asusHeader = 0x800
	hpHeader   = 0x320
	ecSize     = 128 << 10
	maxDepth   = 4
	maxMember  = 1 << 30
)

var efdSignature = []byte{0xaa, 0x55, 0xaa, 0x55}

type Image struct {
	Path string
	Data []byte
}

type Package struct {
	Images []Image
	EC     []byte
}

func Open(ctx context.Context, name string) (*Package, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var w walker
	if err := w.walk(ctx, filepath.Base(name), data, 0); err != nil {
		return nil, err
	}
	if len(w.pkg.Images) == 0 {
		return nil, errors.Join(slices.Insert(w.warnings, 0, fmt.Errorf("%s: no 32 MB flash image", filepath.Base(name)))...)
	}
	sort.SliceStable(w.pkg.Images, func(i, j int) bool {
		a, b := w.pkg.Images[i], w.pkg.Images[j]
		if ra, rb := rank(a.Path), rank(b.Path); ra != rb {
			return ra > rb
		}
		return a.Path < b.Path
	})
	return &w.pkg, nil
}

func rank(p string) int {
	p, r := strings.ToLower(p), 0
	if strings.Contains(p, "395") {
		r += 4
	}
	if strings.Contains(p, "faex1") {
		r += 2
	}
	if hasExt(p, ".bin", ".rom") {
		r++
	}
	return r
}

type walker struct {
	pkg      Package
	warnings []error
}

func (w *walker) walk(ctx context.Context, name string, data []byte, depth int) error {
	if isCandidate(name, len(data)) {
		if img := flashFrom(data); img != nil {
			w.pkg.Images = append(w.pkg.Images, Image{Path: name, Data: img})
			return nil
		}
	}
	if len(data) == ecSize && bytes.Contains(data, []byte("V9.4.0.1.")) {
		if w.pkg.EC == nil {
			w.pkg.EC = data
		}
		return nil
	}
	if depth > maxDepth {
		return nil
	}
	if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		return w.walkZip(ctx, name, zr, depth)
	}
	var err error
	switch {
	case bytes.HasPrefix(data, []byte("Rar!\x1a\x07")):
		err = w.walkRAR(ctx, name, data, depth)
	case hasExt(name, ".7z", ".exe"):
		err = w.walk7z(ctx, name, data, depth)
	}
	if err != nil {
		w.warnings = append(w.warnings, err)
	}
	return nil
}

func (w *walker) walkZip(ctx context.Context, name string, zr *zip.Reader, depth int) error {
	files := append([]*zip.File(nil), zr.File...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	for _, f := range files {
		if f.FileInfo().IsDir() || ignored(f.Name) {
			continue
		}
		if f.UncompressedSize64 > maxMember {
			continue
		}
		r, err := f.Open()
		if err != nil {
			w.warnings = append(w.warnings, fmt.Errorf("%s/%s: %w", name, f.Name, err))
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, maxMember))
		if cerr := r.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			w.warnings = append(w.warnings, fmt.Errorf("%s/%s: %w", name, f.Name, err))
			continue
		}
		if err := w.walk(ctx, path.Join(name, f.Name), b, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// walkRAR tries no password first, then "123", which GPD puts on its archives.
func (w *walker) walkRAR(ctx context.Context, name string, data []byte, depth int) error {
	var err error
	for _, opts := range [][]rardecode.Option{nil, {rardecode.Password("123")}} {
		var files map[string][]byte
		if files, err = readRAR(data, opts); err != nil {
			continue
		}
		for _, n := range slices.Sorted(maps.Keys(files)) {
			if err := w.walk(ctx, path.Join(name, n), files[n], depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("%s: rar: %w", name, err)
}

func readRAR(data []byte, opts []rardecode.Option) (map[string][]byte, error) {
	r, err := rardecode.NewReader(bytes.NewReader(data), opts...)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for {
		h, err := r.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if h.IsDir || h.UnPackedSize > maxMember || ignored(h.Name) {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, maxMember))
		if err != nil {
			return nil, err
		}
		files[filepath.ToSlash(h.Name)] = b
	}
}

func (w *walker) walk7z(ctx context.Context, name string, data []byte, depth int) error {
	tool := ""
	for _, t := range []string{"7zz", "7z", "7za"} {
		if p, err := exec.LookPath(t); err == nil {
			tool = p
			break
		}
	}
	if tool == "" {
		return fmt.Errorf("%s: 7-Zip (7zz) is needed to unpack this file", name)
	}
	tmp, err := os.MkdirTemp("", "strix-bios-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	in, out := filepath.Join(tmp, "in"+strings.ToLower(path.Ext(name))), filepath.Join(tmp, "out")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return err
	}
	if msg, err := exec.CommandContext(ctx, tool, "x", "-y", "-p", "-o"+out, in).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: 7-Zip: %w: %s", name, err, lastLine(msg))
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	files := root.FS()
	return fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || ignored(p) {
			return err
		}
		if fi, err := d.Info(); err != nil || fi.Size() > maxMember {
			return err
		}
		b, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		return w.walk(ctx, path.Join(name, p), b, depth+1)
	})
}

func isCandidate(name string, size int) bool {
	if size == FlashSize || size == FlashSize+asusHeader {
		return true
	}
	return hasExt(name, ".cap", ".fd", ".bin") && size > FlashSize && size < 2*FlashSize
}

func flashFrom(d []byte) []byte {
	at := func(off int, sig []byte) bool { return len(d) >= off+len(sig) && bytes.Equal(d[off:off+len(sig)], sig) }
	switch {
	case len(d) == FlashSize:
		return d
	case len(d) == FlashSize+asusHeader && at(0x20800, efdSignature):
		return d[asusHeader:]
	case len(d) > FlashSize+hpHeader && at(0x20320, efdSignature) && len(bytes.Trim(d[4:0x100], "\x00")) == 0:
		return d[hpHeader : hpHeader+FlashSize]
	case len(d) > FlashSize && len(d) < 2*FlashSize:
		for p := 1; ; p++ {
			i := bytes.Index(d[p:], efdSignature)
			if i < 0 {
				return nil
			}
			p += i
			o := p - 0x20000
			if o >= 0 && o+FlashSize <= len(d) && len(bytes.Trim(d[o+FlashSize-16:o+FlashSize], "\x00")) != 0 {
				return d[o : o+FlashSize]
			}
		}
	}
	return nil
}

func ignored(name string) bool {
	return strings.Contains(name, "__MACOSX") || strings.HasPrefix(path.Base(filepath.ToSlash(name)), "._")
}

func hasExt(name string, exts ...string) bool {
	e := strings.ToLower(path.Ext(name))
	return slices.Contains(exts, e)
}

func lastLine(b []byte) string {
	l := strings.Split(strings.TrimSpace(string(b)), "\n")
	return l[len(l)-1]
}
