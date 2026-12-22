package machine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/assets"
)

const (
	sector       = 512
	partStart    = 2048
	partSectors  = 65536
	perCluster   = 4
	reserved     = 1
	fatSectors   = 64
	rootEntries  = 512
	rootStart    = reserved + 2*fatSectors
	dataStart    = rootStart + rootEntries*32/sector
	dirAttribute = 0x10
)

func writeShellDisk(file, script string) error {
	efi, err := os.ReadFile(Shared("shellx64.efi"))
	if err != nil {
		return err
	}
	nsh := strings.ReplaceAll(string(assets.Read(filepath.Join("disks", script))), "\n", "\r\n")
	img, err := shellDisk(efi, []byte(nsh))
	if err != nil {
		return err
	}
	return os.WriteFile(file, img, 0o600)
}

func shellDisk(efi, nsh []byte) ([]byte, error) {
	le := binary.LittleEndian
	img := make([]byte, (partStart+partSectors)*sector)
	entry := img[0x1be:]
	entry[4] = 0x0e
	le.PutUint32(entry[8:], partStart)
	le.PutUint32(entry[12:], partSectors)
	copy(img[510:], []byte{0x55, 0xaa})

	vol := img[partStart*sector:]
	copy(vol, "\xeb\x3c\x90MSDOS5.0")
	le.PutUint16(vol[11:], sector)
	vol[13] = perCluster
	le.PutUint16(vol[14:], reserved)
	vol[16] = 2
	le.PutUint16(vol[17:], rootEntries)
	vol[21] = 0xf8
	le.PutUint16(vol[22:], fatSectors)
	le.PutUint32(vol[28:], partStart)
	le.PutUint32(vol[32:], partSectors)
	vol[36], vol[38] = 0x80, 0x29
	copy(vol[43:], "STRIX      FAT16   ")
	copy(vol[510:], []byte{0x55, 0xaa})

	fat := vol[reserved*sector:][:fatSectors*sector]
	le.PutUint32(fat, 0xfffffff8)
	next := uint16(2)
	put := func(data []byte) uint16 {
		first := next
		for len(data) > 0 {
			copy(vol[(dataStart+int(next-2)*perCluster)*sector:][:perCluster*sector], data)
			data = data[min(len(data), perCluster*sector):]
			link := next + 1
			if len(data) == 0 {
				link = 0xffff
			}
			le.PutUint16(fat[next*2:], link)
			next++
		}
		return first
	}
	dirEntry := func(name string, attr byte, first uint16, size int) []byte {
		e := make([]byte, 32)
		copy(e, name)
		e[11] = attr
		le.PutUint16(e[24:], 0x5a21)
		le.PutUint16(e[26:], first)
		le.PutUint32(e[28:], uint32(size))
		return e
	}
	if len(efi)+len(nsh) > partSectors*sector/2 {
		return nil, errors.New("the UEFI Shell does not fit the disk")
	}
	efiFile, nshFile := put(efi), put(nsh)
	boot, parent := next, next+1
	put(bytes.Join([][]byte{
		dirEntry(".          ", dirAttribute, boot, 0),
		dirEntry("..         ", dirAttribute, parent, 0),
		dirEntry("BOOTX64 EFI", 0, efiFile, len(efi)),
	}, nil))
	put(bytes.Join([][]byte{
		dirEntry(".          ", dirAttribute, parent, 0),
		dirEntry("..         ", dirAttribute, 0, 0),
		dirEntry("BOOT       ", dirAttribute, boot, 0),
	}, nil))
	copy(vol[rootStart*sector:], dirEntry("EFI        ", dirAttribute, parent, 0))
	copy(vol[rootStart*sector+32:], dirEntry("STARTUP NSH", 0, nshFile, len(nsh)))
	copy(vol[(reserved+fatSectors)*sector:], fat)
	return img, nil
}
