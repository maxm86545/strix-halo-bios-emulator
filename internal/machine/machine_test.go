package machine_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/firmware"
	"github.com/maxm86545/strix-halo-bios-emulator/internal/machine"
)

func TestVideoROM(t *testing.T) {
	if _, err := os.Stat(machine.Shared("edk2-x86_64-code.fd.bz2")); err != nil {
		t.Skip("OVMF is available in the Docker image only")
	}
	for _, legacy := range []bool{true, false} {
		var c firmware.Config
		c.Width, c.Height, c.VideoADR, c.LegacyVGA = 1024, 768, 0x80010400, legacy
		rom, err := machine.VideoROM(c)
		require.NoError(t, err)
		assert.Zero(t, len(rom)%512)
		assert.Len(t, rom, int(binary.LittleEndian.Uint16(rom[2:]))*512)
		lastMode := rom[0x200+0x61e0+29*8:]
		assert.Equal(t, uint32(1024), binary.LittleEndian.Uint32(lastMode))
		assert.Equal(t, uint32(768), binary.LittleEndian.Uint32(lastMode[4:]))
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"a.zip/b/FAEX1 1.11(x).bin": "FAEX1-1.11-x", "X53_01080000.bin": "X53_01080000", "...": "bios",
	} {
		assert.Equal(t, want, machine.Name(in))
	}
	for _, bad := range []string{"", "..", "a/b", "a b"} {
		require.Error(t, machine.CheckName(bad), bad)
	}
}

func TestShellDisk(t *testing.T) {
	efi, nsh := bytes.Repeat([]byte("MZ"), 5000), []byte("reset\r\n")
	img, err := machine.ShellDisk(efi, nsh)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x55, 0xaa}, img[510:512])
	assert.Equal(t, 1, bytes.Count(img, efi))
	assert.Equal(t, 1, bytes.Count(img, nsh))
	assert.Contains(t, string(img), "STARTUP NSH")
	_, err = machine.ShellDisk(make([]byte, 64<<20), nsh)
	require.Error(t, err)
}
