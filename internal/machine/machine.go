package machine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/assets"
)

type Options struct {
	QEMU  string
	Disk  string
	Extra []string
}

type Machine struct {
	err    error
	fw     *Firmware
	cmd    *exec.Cmd
	qmp    *qmp
	done   chan struct{}
	tmp    string
	resets atomic.Int32
}

func FindQEMU(explicit string) (string, error) {
	const bin = "qemu-system-x86_64"
	paths := []string{explicit}
	if explicit == "" {
		paths = []string{os.Getenv("STRIX_QEMU")}
		if self, err := os.Executable(); err == nil {
			paths = append(paths, filepath.Join(filepath.Dir(self), "qemu", "build", bin))
		}
		paths = append(paths, filepath.Join("qemu", "build", bin))
		if p, err := exec.LookPath(bin); err == nil {
			paths = append(paths, p)
		}
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			if p == explicit {
				return "", err
			}
			continue
		}
		if bytes.Contains(b, []byte("STRIX_REGS")) {
			return filepath.Abs(p)
		}
		if p == explicit {
			return "", fmt.Errorf("%s is built without strix.patch", p)
		}
	}
	return "", errors.New("no patched QEMU found: run qemu/build.sh first or pass --qemu")
}

func Start(ctx context.Context, fw *Firmware, o Options) (*Machine, error) {
	if err := fw.writePlatform(); err != nil {
		return nil, err
	}
	m := new(Machine)
	m.fw, m.done = fw, make(chan struct{})
	var err error
	if m.tmp, err = os.MkdirTemp("", "strix-"); err != nil { // sockets need a short path
		return nil, err
	}
	args, err := m.args(o)
	if err == nil {
		err = m.start(ctx, o.QEMU, args)
	}
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(m.tmp))
	}
	return m, nil
}

const device = "-device"

func (m *Machine) args(o Options) ([]string, error) {
	c := m.fw.Config
	a := []string{
		"-name", m.fw.Name, "-msg", "timestamp=on", "-qmp", "stdio",
		"-accel", "tcg,thread=multi", "-m", "128G", "-smp", "32,sockets=1,dies=2,cores=8,threads=2",
		"-cpu", "EPYC,family=26,model=112,stepping=0,umip=on",
		"-bios", "reset.rom", // only a formality: the cores start from the copy in DRAM
		device, fmt.Sprintf("loader,file=body.bin,addr=%#x,force-raw=on", c.BodyAddr),
		device, fmt.Sprintf("loader,file=apob.bin,addr=%#x,force-raw=on", c.APOBAddr),
		device, "loader,file=psp-hob.bin,addr=0x7d700000,force-raw=on",
		"-serial", "file:serial.log",
		"-chardev", "file,id=post,path=post.log", device, "isa-debugcon,iobase=0x80,chardev=post",
		"-net", "none", "-vga", "none", "-rtc", "clock=host,base=" + time.Now().Format("2006-01-02T15:04:05"),
		device, fmt.Sprintf("VGA,bus=pcie.0,addr=0x1e,vgamem_mb=16,xres=%d,yres=%d,romfile=vga.rom", c.Width, c.Height),
		device, "qemu-xhci,id=xhci,bus=pcie.0,addr=0x1d",
	}
	port := max(c.USBPort, 1)
	a = append(a,
		device, "usb-kbd,bus=xhci.0,port="+strconv.Itoa(port),
		device, "usb-mouse,bus=xhci.0,port="+strconv.Itoa(port+1))

	machine := "q35,pit=off"
	if runtime.GOOS == "linux" { // the guest uses a small part of the 128 GB, do not make the kernel promise all of it
		machine += ",memory-backend=ram"
		a = append(a, "-object", "memory-backend-ram,id=ram,size=128G,reserve=off")
	}
	a = append(a, "-machine", machine)

	disk := "driver=null-co,node-name=nvm0,size=2000398934016,read-zeroes=on"
	if o.Disk == "" && c.SetupByDisk {
		o.Disk = m.fw.path("setup-disk.img")
		if err := writeShellDisk(o.Disk, "enter-setup.nsh"); err != nil {
			return nil, err
		}
	}
	if o.Disk != "" {
		p, err := filepath.Abs(o.Disk)
		if err != nil {
			return nil, err
		}
		disk = "driver=raw,node-name=nvm0,file.driver=file,file.filename=" + strings.ReplaceAll(p, ",", ",,")
	}
	a = append(a, "-blockdev", disk, device, "nvme,drive=nvm0,bus=pcie.0,addr=0x1c,serial=S0000000000000,"+
		"model=Samsung SSD 990 PRO 2TB,firmware-version=8B2QJXD7")

	vnc := fmt.Sprintf("unix:%s,websocket=unix:%s", filepath.Join(m.tmp, "vnc"), m.VNCSocket())
	a = append(a, "-display", "none", "-vnc", vnc)
	return append(a, o.Extra...), nil
}

func (m *Machine) start(ctx context.Context, qemu string, args []string) error {
	log, err := os.Create(m.fw.path("qemu.log"))
	if err != nil {
		return err
	}
	c := m.fw.Config
	m.cmd = exec.CommandContext(ctx, qemu, args...)
	m.cmd.Dir, m.cmd.Stderr = m.fw.Dir, log
	m.cmd.Env = append(os.Environ(),
		"STRIX_REGS=machine.regs", "STRIX_LOG=hw.log", fmt.Sprintf("STRIX_RESET_CS=%#x", c.ResetCS))
	if c.APResetCS != 0 {
		m.cmd.Env = append(m.cmd.Env, fmt.Sprintf("STRIX_AP_RESET_CS=%#x", c.APResetCS))
	}
	in, err := m.cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := m.cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := m.cmd.Start(); err != nil {
		return err
	}
	m.qmp = newQMP(in, out, func(e string) {
		if e == "RESET" {
			m.resets.Add(1)
		}
	})
	go func() {
		m.err = m.cmd.Wait()
		_ = log.Close()
		_ = os.RemoveAll(m.tmp)
		close(m.done)
	}()
	if err := m.qmp.call("qmp_capabilities", nil); err != nil {
		m.Stop()
		b, _ := os.ReadFile(m.fw.path("qemu.log"))
		for l := range strings.Lines(string(b)) {
			if !strings.Contains(l, "warning:") {
				err = fmt.Errorf("%w\n%s", err, strings.TrimSpace(l))
			}
		}
		return err
	}
	return nil
}

func (m *Machine) VNCSocket() string { return filepath.Join(m.tmp, "ws") }

func (m *Machine) Done() <-chan struct{} { return m.done }

func (m *Machine) Resets() int { return int(m.resets.Load()) }

func (m *Machine) Stop() {
	_ = m.cmd.Process.Kill()
	<-m.done
}

func (m *Machine) Quit() {
	time.Sleep(2500 * time.Millisecond)
	if m.qmp.call("quit", nil) != nil {
		_ = m.cmd.Process.Kill()
	}
	<-m.done
}

// Paths in the register table are relative: it has no way to quote spaces.
func (f *Firmware) writePlatform() error {
	rom, err := videoROM(f.Config)
	if err != nil {
		return err
	}
	extra, err := os.ReadFile(f.path("extra.regs"))
	if err != nil {
		return err
	}
	reset := bytes.Repeat([]byte{0xff}, 64<<10)
	if f.Config.FlashTailROM {
		flash, err := os.ReadFile(f.path("flash.bin"))
		if err != nil {
			return err
		}
		reset = flash[len(flash)-len(reset):]
	}
	const files = "pci pci-config.txt\nbarmem 0x2 0x44 0x80000 iommu.bin\n"
	regs := assets.Regs("platform") + files + assets.Regs("base") + string(extra)
	for name, b := range map[string][]byte{
		"vga.rom":        rom,
		"reset.rom":      reset,
		"machine.regs":   []byte(regs),
		"pci-config.txt": assets.Read("pci-config.txt"),
		"iommu.bin":      assets.Read("iommu.bin"),
		"apob.bin":       assets.Read("apob.bin"),
		"psp-hob.bin":    assets.Read("psp-hob.bin"),
	} {
		if err := os.WriteFile(f.path(name), b, 0o600); err != nil {
			return err
		}
	}
	return nil
}
