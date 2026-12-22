package machine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/assets"
	"github.com/maxm86545/strix-halo-bios-emulator/internal/firmware"
)

type Firmware struct {
	Name   string
	Dir    string
	Config firmware.Config
}

func Add(ctx context.Context, dataDir, src, name, pick string) (*Firmware, []string, error) {
	pkg, err := firmware.Open(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	images := pkg.Images
	if pick != "" {
		images = nil
		for _, i := range pkg.Images {
			if strings.Contains(strings.ToLower(i.Path), strings.ToLower(pick)) {
				images = append(images, i)
			}
		}
		if len(images) == 0 {
			return nil, nil, fmt.Errorf("no image matches %q, the package has:\n%s", pick, list(pkg.Images))
		}
	}
	var notes []string
	if len(images) > 1 {
		notes = append(notes, "several images in the package, the first is used (--image chooses another):\n"+list(images))
	}
	sum := sha256.Sum256(images[0].Data)
	if name == "" {
		name = Name(images[0].Path)
	}
	if err := checkName(name); err != nil {
		return nil, nil, err
	}
	hash := hex.EncodeToString(sum[:])
	if fw, err := Load(dataDir, name); err == nil && fw.Config.SHA256 == hash {
		return fw, append(notes, "already prepared, saved settings are kept"), nil
	}
	p, err := firmware.Prepare(images[0].Data, assets.Read("ecram.bin"), pkg.EC)
	if err != nil {
		return nil, nil, err
	}
	p.Config.Source, p.Config.SHA256 = images[0].Path, hash
	fw := &Firmware{Name: name, Dir: filepath.Join(dataDir, name), Config: p.Config}
	if err := os.MkdirAll(fw.Dir, 0o750); err != nil {
		return nil, nil, err
	}
	conf, err := json.Marshal(p.Config, jsontext.WithIndent("  "))
	if err != nil {
		return nil, nil, err
	}
	if err := remove(fw.path("cmos.bin")); err != nil {
		return nil, nil, err
	}
	for f, b := range map[string][]byte{
		"flash.bin":      p.Flash,
		"flash-orig.bin": p.Flash,
		"body.bin":       p.Body,
		"ecram.bin":      p.ECRAM,
		"extra.regs":     []byte(p.Regs),
	} {
		if err := os.WriteFile(fw.path(f), b, 0o600); err != nil {
			return nil, nil, err
		}
	}
	return fw, append(notes, p.Notes...), os.WriteFile(fw.path("config.json"), append(conf, '\n'), 0o600)
}

func Load(dataDir, name string) (*Firmware, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	fw := new(Firmware)
	fw.Name, fw.Dir = name, filepath.Join(dataDir, name)
	b, err := os.ReadFile(fw.path("config.json"))
	if err != nil {
		return nil, err
	}
	return fw, json.Unmarshal(b, &fw.Config)
}

func (f *Firmware) Reset() error {
	b, err := os.ReadFile(f.path("flash-orig.bin"))
	if err != nil {
		return err
	}
	if err := remove(f.path("cmos.bin")); err != nil {
		return err
	}
	return os.WriteFile(f.path("flash.bin"), b, 0o600)
}

func remove(file string) error {
	if err := os.Remove(file); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (f *Firmware) path(name string) string { return filepath.Join(f.Dir, name) }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func Name(p string) string {
	b := filepath.Base(p)
	b = strings.Trim(unsafeName.ReplaceAllString(strings.TrimSuffix(b, filepath.Ext(b)), "-"), "-.")
	if b == "" {
		return "bios"
	}
	return b
}

func checkName(n string) error {
	if n == "" || unsafeName.MatchString(n) || strings.HasPrefix(n, ".") {
		return fmt.Errorf("bad firmware name %q: use letters, digits, dot, dash and underscore", n)
	}
	return nil
}

func list(images []firmware.Image) string {
	s := make([]string, 0, len(images))
	for _, i := range images {
		s = append(s, "  "+i.Path)
	}
	return strings.Join(s, "\n")
}
