package assets

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
)

//go:embed regs disks *.gz *.hex
var files embed.FS

func Read(name string) []byte {
	b, err := read(name)
	if err != nil {
		panic(fmt.Sprintf("assets: %s: %v", name, err))
	}
	return b
}

func read(name string) ([]byte, error) {
	if b, err := files.ReadFile(name); err == nil {
		return b, nil
	}
	if b, err := files.ReadFile(strings.TrimSuffix(name, ".bin") + ".hex"); err == nil {
		return parseHex(string(b))
	}
	b, err := files.ReadFile(name + ".gz")
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// parseHex reads "offset: bytes" lines; omitted lines are zeros, the last line without bytes gives the size.
func parseHex(text string) ([]byte, error) {
	var out []byte
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		at, data, _ := strings.Cut(line, ":")
		offset, err := strconv.ParseUint(at, 16, 24)
		if err != nil {
			return nil, err
		}
		b, err := hex.DecodeString(strings.Join(strings.Fields(data), ""))
		if err != nil {
			return nil, err
		}
		out = append(out, make([]byte, int(offset)+len(b)-len(out))...)
		copy(out[offset:], b)
	}
	return out, nil
}

func Regs(name string) string { return string(Read("regs/" + name + ".regs")) }
