package firmware

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"

	"github.com/ulikunitz/xz/lzma"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/assets"
)

type Kind string

const (
	AMI    Kind = "ami"
	Insyde Kind = "insyde"
	HP     Kind = "hp"
)

type Config struct {
	Source       string   `json:"source"`
	SHA256       string   `json:"sha256"`
	Kind         Kind     `json:"kind"`
	SetupKeys    []string `json:"setupKeys"`
	Height       int      `json:"height"`
	APOBAddr     uint64   `json:"apobAddr"`
	Width        int      `json:"width"`
	ResetCS      uint64   `json:"resetCs"`
	BodyAddr     uint64   `json:"bodyAddr"`
	KeyEvery     int      `json:"keyEvery"`
	APResetCS    uint64   `json:"apResetCs,omitzero"`
	USBPort      int      `json:"usbPort,omitzero"`
	VideoADR     uint32   `json:"videoAdr"`
	LegacyVGA    bool     `json:"legacyVga"`
	SetupByDisk  bool     `json:"setupByDisk,omitzero"`
	FlashTailROM bool     `json:"flashTailRom,omitzero"`
}

type Prepared struct {
	Regs   string
	Flash  []byte
	Body   []byte
	ECRAM  []byte
	Notes  []string
	Config Config
}

func (p *Prepared) note(f string, a ...any) { p.Notes = append(p.Notes, fmt.Sprintf(f, a...)) }

type biosEntry struct {
	flags     byte
	size, src uint64
	dst       uint64
}

func Prepare(image, ecram, ecFirmware []byte) (*Prepared, error) {
	if len(image) != FlashSize {
		return nil, fmt.Errorf("the image is %d bytes, expected %d", len(image), FlashSize)
	}
	p := new(Prepared)
	p.Flash, p.ECRAM = bytes.Clone(image), bytes.Clone(ecram)
	p.dropTrainingStamp()
	p.disableSecureBoot()

	entries, apob, apcb := directories(p.Flash)
	c := &p.Config
	c.APOBAddr, c.VideoADR, c.Width, c.Height, c.LegacyVGA = apob, 0x80010100, 800, 600, true
	c.SetupKeys, c.KeyEvery = []string{"delete", "f2"}, 1
	if err := p.unpackBody(entries); err != nil {
		return nil, err
	}
	c.ResetCS = c.BodyAddr + uint64(len(p.Body)) - 0x10000
	if c.Kind == HP {
		p.fillAPCB(apcb)
	}
	if ecFirmware != nil {
		if err := p.ecFromFirmware(ecFirmware); err != nil {
			return nil, err
		}
	}
	p.matchECVersion()

	fevm := bytes.Contains(p.Flash, []byte("EC PRINTF UART2 OK !!!"))
	switch c.Kind {
	case AMI:
	case Insyde:
		c.VideoADR = 0x80010400
		p.Regs += assets.Regs("insyde")
		if bytes.Contains(p.Flash, []byte("Lenovo")) { // USB works on xHCI ports 6-8 only; the F2 window is easy to miss
			c.USBPort, c.Width, c.Height, c.SetupByDisk = 2, 1920, 1080, true
		}
	case HP:
		// The graphical menu is exactly 1024x768 and corrupts its heap on smaller modes. F10 inside the menu means
		// "save and exit", so the key is pressed rarely. SEC and PEI run from the flash window below 4 GB, hence the
		// real tail of the flash there.
		c.Width, c.Height, c.SetupKeys, c.KeyEvery = 1024, 768, []string{"f10"}, 8
		c.LegacyVGA, c.APResetCS, c.FlashTailROM = false, 0x100f0000, true
		p.Regs += assets.Regs("hp")
	}
	if o60, ok := apcb[0x60]; ok {
		if o68, ok := apcb[0x68]; ok { // what ABL does with the frame buffer size requested in APCB
			p.Regs += fmt.Sprintf("apobuma %#x %#x\napobuma %#x %#x\n", apob, o60, apob, o68)
		}
	}
	if isGeekom(p.Flash) { // its driver waits forever for a card reader that is only a register snapshot here
		p.Regs += "pcihide 0xc200 0x0\n"
	}
	if fevm {
		p.Regs += "pcipass 0xc500 0xe0\npcipass 0xe0 0xffffff\npciid 0xc500 0xa80c144d 0xa801144d\n"
	}
	if !fevm {
		p.Regs += assets.Regs("quirks")
	}
	return p, nil
}

func directories(flash []byte) (entries []biosEntry, apob uint64, apcb map[byte]uint64) {
	apob, apcb = 0xa200000, map[byte]uint64{}
	each(flash, []byte("$BL2"), func(o int) {
		if o+16 > len(flash) {
			return
		}
		n := binary.LittleEndian.Uint32(flash[o+8:])
		if n == 0 || n > 64 || o+16+int(n)*24 > len(flash) {
			return
		}
		for i := range int(n) {
			e := flash[o+16+i*24:]
			typ, size := e[0], uint64(binary.LittleEndian.Uint32(e[4:]))
			src, dst := binary.LittleEndian.Uint64(e[8:]), binary.LittleEndian.Uint64(e[16:])
			switch typ {
			case 0x62:
				entries = append(entries, biosEntry{flags: e[2], size: size, src: src & (FlashSize - 1), dst: dst})
			case 0x61:
				apob = dst
			case 0x60, 0x68:
				if _, ok := apcb[typ]; ok {
					continue
				}
				v := src & (1<<62 - 1)
				switch src >> 62 { // address mode: 1 - flash offset, 2 - from the directory, 0 - x86 address
				case 1:
					apcb[typ] = v
				case 2:
					apcb[typ] = uint64(o) + v
				default:
					apcb[typ] = v & (FlashSize - 1)
				}
			}
		}
	})
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.flags&0x10 != b.flags&0x10 {
			return a.flags&0x10 != 0
		}
		return a.src < b.src
	})
	return entries, apob, apcb
}

func (p *Prepared) unpackBody(entries []biosEntry) error {
	for _, e := range entries {
		if e.src+0x100 >= FlashSize || e.size <= 0x100 {
			continue
		}
		x := inflate(p.Flash[e.src+0x100 : min(e.src+e.size, FlashSize)])
		if len(x) < 0x80 {
			continue
		}
		// AMI puts a 0x80 byte header in front of the code, with Insyde it is a firmware volume right away
		if string(x[0x28:0x2c]) == "_FVH" {
			p.Config.Kind, p.Body, p.Config.BodyAddr = Insyde, x, e.dst
		} else {
			p.Config.Kind, p.Body, p.Config.BodyAddr = AMI, x[0x80:], e.dst+0x80
		}
		return nil
	}
	for _, e := range entries { // HP: not compressed, the last 16 bytes hold the jump of the reset vector
		if e.size < 16 || e.src+e.size > FlashSize {
			continue
		}
		raw := p.Flash[e.src : e.src+e.size]
		tail := raw[len(raw)-16:]
		jump := bytes.IndexByte(tail, 0xe9) >= 0 || bytes.IndexByte(tail, 0xea) >= 0
		if !jump || len(bytes.Trim(tail, "\xff")) == 0 {
			continue
		}
		p.Config.Kind, p.Body, p.Config.BodyAddr = HP, bytes.Clone(raw), e.dst
		if e.dst >= 0xf0000000 { // ZBook Ultra G3a: no copy in DRAM, runs from the flash window
			p.Config.BodyAddr = 1<<32 - e.size
		}
		return nil
	}
	return errors.New("no usable x86 part (type 0x62 entry) in the BIOS directories")
}

// A training date over 30 days old makes the firmware ask the PSP for a new training and reset; without a PSP it
// never ends.
func (p *Prepared) dropTrainingStamp() {
	each(p.Flash, []byte("AmdMemMcsrTimeStamp\x00"), func(o int) {
		if h := o - 11; isLiveNVAR(p.Flash, h) {
			p.Flash[h+9] &= 0x7f
			p.note("AmdMemMcsrTimeStamp at %#x dropped", h)
		}
	})
}

// With Secure Boot the unsigned option ROM of the emulated display is not started and the screen stays black.
func (p *Prepared) disableSecureBoot() {
	each(p.Flash, []byte("SecureBootSetup\x00"), func(o int) {
		if h := o - 11; isLiveNVAR(p.Flash, h) && o+16 < len(p.Flash) && p.Flash[o+16] == 1 {
			p.Flash[o+16] = 0
			p.note("Secure Boot is turned off")
		}
	})
}

func isLiveNVAR(b []byte, h int) bool {
	return h >= 0 && string(b[h:h+4]) == "NVAR" && b[h+9]&0x82 == 0x82
}

func (p *Prepared) fillAPCB(apcb map[byte]uint64) {
	o60, ok60 := apcb[0x60]
	o68, ok68 := apcb[0x68]
	if !ok60 || !ok68 || o68+12 > FlashSize || string(p.Flash[o68:o68+4]) != "APCB" {
		return
	}
	n := uint64(binary.LittleEndian.Uint32(p.Flash[o68+8:]))
	if o60+n > FlashSize || o68+n > FlashSize || len(bytes.Trim(p.Flash[o60:o60+n], "\xff")) != 0 {
		return
	}
	copy(p.Flash[o60:o60+n], p.Flash[o68:o68+n])
	p.note("empty APCB slot at %#x filled from the backup", o60)
}

var (
	ecVersion = regexp.MustCompile(`V(\d+)\.(\d+)\.(\d+)\.(\d+)\.(\d+)\$`)
	ecDate    = regexp.MustCompile(`20(\d\d)/(\d\d)/(\d\d)\$`)
	ecTime    = regexp.MustCompile(`(\d\d):(\d\d):(\d\d)\$`)
)

func (p *Prepared) ecFromFirmware(fw []byte) error {
	for _, f := range []struct {
		re *regexp.Regexp
		at int
	}{{ecVersion, 0}, {ecTime, 8}, {ecDate, 12}} {
		m := f.re.FindSubmatch(fw)
		if m == nil {
			return errors.New("the EC firmware has no version or build time")
		}
		for i, s := range m[1:] {
			v, err := strconv.ParseUint(string(s), 10, 8)
			if err != nil {
				return fmt.Errorf("EC version: %w", err)
			}
			p.ECRAM[f.at+i] = byte(v)
		}
	}
	return nil
}

// Some boards compare the EC version with a constant and power off on a mismatch.
func (p *Prepared) matchECVersion() {
	want := map[uint32]bool{}
	Volumes(p.Flash, func(b []byte) {
		each(b, []byte{0x41, 0x6b, 0xd3, 0x64, 0x66, 0x03, 0xd0}, func(o int) { // imul $100,%r11d,%edx; add %ax,%dx; compare
			c := b[o+7:]
			switch {
			case len(c) >= 8 && c[0] == 0xb8 && c[3] == 0 && c[4] == 0 && c[5] == 0x66 && c[6] == 0x3b && c[7] == 0xd0:
				want[uint32(c[1])|uint32(c[2])<<8] = true
			case len(c) >= 4 && c[0] == 0x66 && c[1] == 0x83 && c[2] == 0xfa:
				want[uint32(c[3])] = true
			case len(c) >= 5 && c[0] == 0x66 && c[1] == 0x81 && c[2] == 0xfa:
				want[uint32(c[3])|uint32(c[4])<<8] = true
			}
		})
	})
	if len(want) == 1 {
		for v := range want {
			p.ECRAM[0], p.ECRAM[1] = byte(v/100), byte(v%100)
			p.note("EC version set to %d.%02d", v/100, v%100)
		}
	}
	if isGPDWin5(p.Flash, p.Body) {
		p.ECRAM[0], p.ECRAM[1] = 2, 99
		p.note("EC version set to 2.99")
	}
}

func isGPDWin5(flash, body []byte) bool {
	if bytes.Contains(flash, []byte("WIN5")) || bytes.Contains(body, []byte("WIN5")) {
		return true
	}
	found := false
	each(body, []byte{0x68, 0xca, 0x02, 0x00, 0x00}, func(o int) {
		rest := body[o+5 : min(o+5+16+5, len(body))]
		found = found || bytes.Index(rest, []byte{0x68, 0xcb, 0x02, 0x00, 0x00}) >= 1
	})
	return found
}

func isGeekom(flash []byte) bool {
	found := false
	each(flash, []byte("$FID"), func(o int) {
		for _, d := range []int{6, 7} {
			found = found || bytes.HasPrefix(flash[min(o+d, len(flash)):], []byte("SH01\x00"))
		}
	})
	return found
}

var lzmaGUID = []byte{0x98, 0x58, 0x4e, 0xee, 0x14, 0x39, 0x59, 0x42, 0x9d, 0x6e, 0xdc, 0x7b, 0xd7, 0x94, 0x03, 0xcf}

func Volumes(b []byte, f func([]byte)) { volumes(b, 0, f) }

func volumes(b []byte, depth int, f func([]byte)) {
	f(b)
	if depth > 3 {
		return
	}
	each(b, lzmaGUID, func(g int) {
		if g < 4 || g+18 > len(b) {
			return
		}
		if at := g - 4 + int(binary.LittleEndian.Uint16(b[g+16:])); at < len(b) {
			if x := unlzma(b[at:]); len(x) > 0 {
				volumes(x, depth+1, f)
			}
		}
	})
}

const maxVolume = 256 << 20

func unlzma(b []byte) []byte {
	if len(b) < lzma.HeaderLen || b[0] >= 9*5*5 {
		return nil
	}
	dict, size := binary.LittleEndian.Uint32(b[1:]), binary.LittleEndian.Uint64(b[5:])
	if dict > maxVolume || (size > maxVolume && size != 1<<64-1) {
		return nil
	}
	r, err := lzma.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	x, err := io.ReadAll(io.LimitReader(r, maxVolume))
	if err != nil {
		return nil
	}
	return x
}

func inflate(b []byte) []byte {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	defer func() { _ = r.Close() }()
	x, err := io.ReadAll(io.LimitReader(r, maxVolume))
	if err != nil {
		return nil
	}
	return x
}

func each(b, sig []byte, f func(offset int)) {
	for o := 0; ; o++ {
		i := bytes.Index(b[o:], sig)
		if i < 0 {
			return
		}
		o += i
		f(o)
	}
}
