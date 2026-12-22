package machine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// menuLit is the number of lit pixels, scaled to 800x600, that tells a menu from a logo or a text screen.
const menuLit = 50000

func (m *Machine) OpenSetup(ctx context.Context) error {
	const attempts = 120
	c, resets := m.fw.Config, -1
	still, last := 0, 0
	for n := 0; n < attempts; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-m.done:
			return fmt.Errorf("QEMU has exited: %w", m.err)
		case <-time.After(time.Second):
		}
		if r := m.Resets(); r != resets {
			resets, n = r, 0
		}
		lit, graphics, err := m.screen()
		if err != nil {
			return err
		}
		if !graphics {
			continue
		}
		if lit > menuLit {
			return nil
		}
		if still++; lit != last {
			still, last = 0, lit
		}
		if still == 5 && len(c.SetupKeys) > 1 { // ASUS without a boot disk shows a list with "Enter Setup" as the only item
			if err := m.qmp.key("ret"); err != nil {
				return err
			}
		}
		if n%c.KeyEvery == 0 {
			for _, k := range c.SetupKeys {
				if err := m.qmp.key(k); err != nil {
					return err
				}
			}
		}
		if n++; n == attempts/2 && len(c.SetupKeys) > 1 { // the key was missed and the firmware fell into the UEFI shell
			for k := range strings.SplitSeq("e x i t ret", " ") {
				if err := m.qmp.key(k); err != nil {
					return err
				}
			}
		}
	}
	return errors.New("the setup menu did not open")
}

func (m *Machine) Press(key string) error { return m.qmp.key(key) }

func (m *Machine) MoveMouse(dx, dy int) error {
	axis := func(name string, v int) inputEvent {
		return inputEvent{Type: "rel", Data: map[string]any{"axis": name, "value": v}}
	}
	return m.qmp.input(axis("x", dx), axis("y", dy))
}

func (m *Machine) MouseButton(name string, down bool) error {
	return m.qmp.input(inputEvent{Type: "btn", Data: map[string]any{"button": name, "down": down}})
}

func (m *Machine) Screenshot(file string) error { return m.qmp.screendump(file) }

func (m *Machine) screen() (lit int, graphics bool, err error) {
	f := m.tmp + "/screen.ppm"
	if err := m.qmp.screendump(f); err != nil {
		return 0, false, err
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return 0, false, err
	}
	var w, h, depth int
	if _, err := fmt.Sscanf(string(b[:min(len(b), 40)]), "P6\n%d %d\n%d\n", &w, &h, &depth); err != nil {
		return 0, false, fmt.Errorf("screendump: %w", err)
	}
	if w <= 640 { // text mode or "Guest has not initialized the display"
		return 0, false, nil
	}
	p := b[len(b)-w*h*3:]
	for i := 0; i+2 < len(p); i += 12 {
		if p[i]|p[i+1]|p[i+2] != 0 {
			lit++
		}
	}
	return lit * 800 * 600 / (w * h), true, nil
}

var (
	stage2 = regexp.MustCompile(`NVTEST-STAGE2\r?\n`)
	done   = regexp.MustCompile(`NVTEST-DONE\r?\n`)
	value  = regexp.MustCompile(`NvTest' DataSize = 0x04\s+00000000: (?:[0-9A-F]{2} ){3}[0-9A-F]{2}`)
)

func CheckSaving(ctx context.Context, fw *Firmware, o Options, limit time.Duration) error {
	o.Disk = fw.path("save-test.img")
	if err := writeShellDisk(o.Disk, "check-saving.nsh"); err != nil {
		return err
	}
	defer func() { _ = os.Remove(o.Disk) }()
	m, err := Start(ctx, fw, o)
	if err != nil {
		return err
	}
	defer m.Stop()
	for _, s := range []struct {
		mark *regexp.Regexp
		fail string
	}{
		{stage2, "the UEFI shell did not start"},
		{done, "the variable is written, but the second boot did not reach the shell"},
	} {
		b, err := m.waitDisk(ctx, o.Disk, s.mark, limit)
		if err != nil {
			return fmt.Errorf("%s: %w", s.fail, err)
		}
		if s.mark == done && len(value.FindAll(b, -1)) < 2 {
			return errors.New("the variable is gone after a reset")
		}
	}
	return nil
}

func (m *Machine) waitDisk(ctx context.Context, disk string, mark *regexp.Regexp, limit time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.done:
			return nil, fmt.Errorf("QEMU has exited: %w", m.err)
		case <-time.After(3 * time.Second):
		}
		b, err := os.ReadFile(disk)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(b, []byte("NVTEST-")) && mark.Match(b) {
			return b, nil
		}
	}
}
