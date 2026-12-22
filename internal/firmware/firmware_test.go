package firmware_test

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/firmware"
)

const bodySize = 0x20000

type entry struct {
	src, dst   uint64
	size       uint32
	typ, flags byte
}

func fakeImage(t *testing.T, body []byte) []byte {
	t.Helper()
	img := bytes.Repeat([]byte{0xff}, firmware.FlashSize)
	copy(img[0x20000:], firmware.EFDSignature)
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	_, err := w.Write(body)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	const dir, src = 0x100000, 0x200000
	entries := []entry{
		{typ: 0x60, flags: 0, size: 0x1000, src: 1<<62 | 0x300000, dst: 0},
		{typ: 0x68, flags: 0, size: 0x1000, src: 2<<62 | 0x1000, dst: 0},
		{typ: 0x61, flags: 0, size: 0, src: 0, dst: 0x9f00000},
		{typ: 0x62, flags: 0x10, size: uint32(0x100 + z.Len()), src: src, dst: 0x9a7ff80},
	}
	copy(img[dir:], "$BL2")
	binary.LittleEndian.PutUint32(img[dir+8:], uint32(len(entries)))
	for i, e := range entries {
		p := img[dir+16+i*24:]
		p[0], p[2] = e.typ, e.flags
		binary.LittleEndian.PutUint32(p[4:], e.size)
		binary.LittleEndian.PutUint64(p[8:], e.src)
		binary.LittleEndian.PutUint64(p[16:], e.dst)
	}
	copy(img[src+0x100:], z.Bytes())
	return img
}

func TestPrepareAMI(t *testing.T) {
	body := bytes.Repeat([]byte{0x90}, bodySize)
	p, err := firmware.Prepare(fakeImage(t, body), make([]byte, 256), nil)
	require.NoError(t, err)
	assert.Equal(t, firmware.AMI, p.Config.Kind)
	assert.Equal(t, uint64(0x9a80000), p.Config.BodyAddr)
	assert.Equal(t, uint64(0x9f00000), p.Config.APOBAddr)
	assert.Equal(t, p.Config.BodyAddr+bodySize-0x80-0x10000, p.Config.ResetCS)
	assert.Contains(t, p.Regs, "apobuma 0x9f00000 0x300000\napobuma 0x9f00000 0x101000\n")
}

func TestPrepareInsyde(t *testing.T) {
	body := make([]byte, bodySize)
	copy(body[0x28:], "_FVH")
	p, err := firmware.Prepare(fakeImage(t, body), make([]byte, 256), nil)
	require.NoError(t, err)
	assert.Equal(t, firmware.Insyde, p.Config.Kind)
	assert.Equal(t, uint64(0x9a7ff80), p.Config.BodyAddr)
	assert.Equal(t, uint32(0x80010400), p.Config.VideoADR)
}

func TestPrepareRejectsGarbage(t *testing.T) {
	for _, size := range []int{100, firmware.FlashSize} {
		_, err := firmware.Prepare(make([]byte, size), make([]byte, 256), nil)
		require.Error(t, err)
	}
}

func TestOpenNestedZip(t *testing.T) {
	img := fakeImage(t, make([]byte, bodySize))
	capsule := append(make([]byte, firmware.ASUSHeader), img...)
	inner := makeZip(t, map[string][]byte{"dir/BOARD.303": capsule, "readme.txt": []byte("hi")})
	pack := makeZip(t, map[string][]byte{"__MACOSX/x.bin": img, "inner.zip": inner})
	file := filepath.Join(t.TempDir(), "pack.zip")
	require.NoError(t, os.WriteFile(file, pack, 0o600))
	p, err := firmware.Open(t.Context(), file)
	require.NoError(t, err)
	require.Len(t, p.Images, 1)
	assert.Equal(t, "pack.zip/inner.zip/dir/BOARD.303", p.Images[0].Path)
	assert.True(t, bytes.Equal(img, p.Images[0].Data))
}

func TestFlashFromCapsules(t *testing.T) {
	img := fakeImage(t, make([]byte, bodySize))
	tail := make([]byte, 0x5000)
	for name, header := range map[string][]byte{
		"raw": nil, "hp": make([]byte, firmware.HPHeader), "insyde": bytes.Repeat([]byte{1}, 0x1234),
	} {
		d := bytes.Join([][]byte{header, img, tail}, nil)
		if header == nil {
			d = img
		}
		assert.True(t, bytes.Equal(img, firmware.FlashFrom(d)), name)
	}
	assert.Nil(t, firmware.FlashFrom(make([]byte, firmware.FlashSize+len(tail))))
}

func makeZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, d := range files {
		w, err := z.Create(n)
		require.NoError(t, err)
		_, err = w.Write(d)
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return b.Bytes()
}
