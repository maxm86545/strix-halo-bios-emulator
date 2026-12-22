package machine

import (
	"bytes"
	"compress/bzip2"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/firmware"
)

// Shared is a third-party file: the Docker image downloads them, $STRIX_SHARE is for running without it.
func Shared(name string) string {
	dir := os.Getenv("STRIX_SHARE")
	if dir == "" {
		dir = "/usr/local/share/strix"
	}
	return filepath.Join(dir, name)
}

const (
	driverSize = 0x9000
	modeTable  = 0x61e0
)

func videoDriver() ([]byte, error) {
	f, err := os.Open(Shared("edk2-x86_64-code.fd.bz2"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	ovmf, err := io.ReadAll(bzip2.NewReader(f))
	if err != nil {
		return nil, err
	}
	var modes, driver []byte
	for _, v := range []uint32{640, 480, 800, 480} {
		modes = binary.LittleEndian.AppendUint32(modes, v)
	}
	firmware.Volumes(ovmf, func(b []byte) {
		if at := bytes.Index(b, modes) - modeTable; at >= 0 && at+driverSize <= len(b) && b[at] == 'M' && b[at+1] == 'Z' {
			driver = bytes.Clone(b[at : at+driverSize])
		}
	})
	if driver == nil {
		return nil, errors.New("QemuVideoDxe is not found in edk2-x86_64-code.fd.bz2")
	}
	return driver, nil
}

func videoROM(c firmware.Config) ([]byte, error) {
	d, err := videoDriver()
	if err != nil {
		return nil, err
	}
	patch := func(at int, old, repl []byte) error {
		if !slices.Equal(d[at:at+len(old)], old) {
			return fmt.Errorf("QemuVideoDxe: unexpected code at %#x", at)
		}
		copy(d[at:], repl)
		return nil
	}
	if err := patch(0x13da, []byte{0x75, 0x04}, []byte{0xeb}); err != nil { // do not hang in ASSERT
		return nil, err
	}
	first := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 640), 480)
	mode := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, uint32(c.Width)), uint32(c.Height))
	if err := patch(modeTable, first, mode); err != nil {
		return nil, err
	}
	for i := range 30 {
		copy(d[modeTable+i*8:], mode)
	}
	adr := []byte{2, 3, 8, 0, 0, 1, 1, 0x80}
	if err := patch(0x2e90, adr, binary.LittleEndian.AppendUint32(slices.Clone(adr[:4]), c.VideoADR)); err != nil {
		return nil, err
	}
	if !c.LegacyVGA {
		for _, p := range []struct {
			old, repl []byte
			at        int
		}{
			{[]byte{0x41, 0x81, 0xe0, 0x10, 0x00, 0x04, 0x00}, []byte{0x41, 0x81, 0xe0, 0, 0, 0, 0}, 0x2d37},
			{[]byte{0x0f, 0x84, 0x41, 0x08, 0, 0}, bytes.Repeat([]byte{0x90}, 6), 0x2d53},
			{[]byte{0x49, 0x81, 0xc8, 0x08, 0x07, 0, 0}, []byte{0x49, 0x81, 0xc8, 0, 0x07, 0, 0}, 0x2d65},
		} {
			if err := patch(p.at, p.old, p.repl); err != nil {
				return nil, err
			}
		}
	}
	return optionROM(d, 0x1234, 0x1111), nil
}

func optionROM(efi []byte, vendor, device uint16) []byte {
	const image, pcir = 0x200, 0x1c
	rom := make([]byte, (image+len(efi)+511)&^511)
	le, blocks := binary.LittleEndian, uint16(len(rom)/512)
	copy(rom, []byte{0x55, 0xaa})
	le.PutUint16(rom[2:], blocks)
	le.PutUint32(rom[4:], 0x0ef1)
	le.PutUint16(rom[8:], 0x0b)
	le.PutUint16(rom[10:], 0x8664)
	le.PutUint16(rom[0x16:], image)
	le.PutUint16(rom[0x18:], pcir)
	p := rom[pcir:]
	copy(p, "PCIR")
	le.PutUint16(p[4:], vendor)
	le.PutUint16(p[6:], device)
	le.PutUint16(p[0x0a:], 0x1c)
	p[0x0c], p[0x0f] = 3, 3
	le.PutUint16(p[0x10:], blocks)
	p[0x14], p[0x15] = 3, 0x80
	copy(rom[image:], efi)
	return rom
}
