package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/machine"
	"github.com/maxm86545/strix-halo-bios-emulator/internal/web"
)

const usage = `Boots the BIOS of AMD Strix Halo computers in QEMU up to the setup menu.

  strix-halo-bios-emulator run   [flags] FILE|NAME   start and show the screen at http://127.0.0.1:6080
  strix-halo-bios-emulator check [flags] FILE|NAME   check that the menu opens and settings survive a reset
  strix-halo-bios-emulator list  [flags]             firmware prepared earlier

FILE is a vendor package (zip, 7z, rar, exe, capsule) or a 32 MB flash image, NAME is a firmware from the list.

Flags:
`

type options struct {
	data       string
	name       string
	image      string
	listen     string
	screenshot string
	machine.Options
	limit   time.Duration
	fresh   bool
	noSetup bool
}

const (
	cmdRun   = "run"
	cmdCheck = "check"
	cmdList  = "list"
)

var errUsage = errors.New("wrong arguments")

func main() {
	log.SetFlags(log.Ltime)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	switch {
	case err == nil:
	case errors.Is(err, errUsage):
		os.Exit(2)
	default:
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	var o options
	fs := flag.NewFlagSet("strix-halo-bios-emulator", flag.ContinueOnError)
	fs.StringVar(&o.data, "data", defaultData(), "directory for prepared firmware and saved settings")
	fs.StringVar(&o.name, "name", "", "name for the prepared firmware (default: from the file name)")
	fs.StringVar(&o.image, "image", "", "part of the path of the image to take from a package with several")
	fs.StringVar(&o.QEMU, "qemu", "", "patched qemu-system-x86_64 (default: $STRIX_QEMU, ./qemu/build, $PATH)")
	fs.StringVar(&o.listen, "listen", "127.0.0.1:6080", "address of the page with the screen; there is no password")
	fs.StringVar(&o.Disk, "disk", "", "raw disk image to connect as the NVMe drive, written in place")
	fs.StringVar(&o.screenshot, "screenshot", "", "save the menu to a .png or .ppm file")
	fs.BoolVar(&o.fresh, "fresh", false, "forget saved settings and start from the factory image")
	fs.BoolVar(&o.noSetup, "no-setup", false, "do not press the setup key")
	fs.DurationVar(&o.limit, "limit", 5*time.Minute, "check: time limit for every boot")
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}
	if len(args) == 0 {
		fs.Usage()
		return errUsage
	}
	cmd := args[0]
	if cmd == "-h" || cmd == "-help" || cmd == "--help" || cmd == "help" {
		fs.SetOutput(os.Stdout)
		fs.Usage()
		return nil
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errUsage
	}
	if cmd == cmdList {
		return list(o.data)
	}
	if (cmd != cmdRun && cmd != cmdCheck) || fs.NArg() != 1 {
		fs.Usage()
		return errUsage
	}

	qemu, err := machine.FindQEMU(o.QEMU)
	if err != nil {
		return err
	}
	o.QEMU = qemu
	fw, err := open(ctx, o, fs.Arg(0))
	if err != nil {
		return err
	}
	if o.fresh || cmd == cmdCheck {
		if err := fw.Reset(); err != nil {
			return err
		}
	}
	log.Printf("%s: %s firmware, %s", fw.Name, fw.Config.Kind, fw.Dir)
	if cmd == cmdCheck {
		return check(ctx, fw, o)
	}
	return show(ctx, fw, o)
}

func open(ctx context.Context, o options, arg string) (*machine.Firmware, error) {
	if _, err := os.Stat(arg); err != nil {
		if fw, lerr := machine.Load(o.data, arg); lerr == nil {
			return fw, nil
		}
		return nil, err
	}
	fw, notes, err := machine.Add(ctx, o.data, arg, o.name, o.image)
	for _, n := range notes {
		log.Print(n)
	}
	return fw, err
}

func show(ctx context.Context, fw *machine.Firmware, o options) error {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", o.listen)
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }()
	m, err := machine.Start(ctx, fw, o.Options)
	if err != nil {
		return err
	}
	h := web.Handler(fw.Name, m.VNCSocket(), machine.Shared("novnc"), m)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(l); err != nil && !errors.Is(err, net.ErrClosed) {
			log.Print(err)
		}
	}()
	log.Printf("screen: http://%s", strings.Replace(l.Addr().String(), "[::]", "127.0.0.1", 1))
	if !o.noSetup {
		if err := setup(ctx, m, o.screenshot); err != nil && ctx.Err() == nil {
			log.Print(err) // the machine keeps running, the user may try the keyboard
		}
	}
	<-m.Done()
	return nil
}

func setup(ctx context.Context, m *machine.Machine, screenshot string) error {
	log.Print("waiting for the menu; the first start resets the machine several times and may take a few minutes")
	start := time.Now()
	if err := m.OpenSetup(ctx); err != nil {
		return err
	}
	log.Printf("the menu is open: %s, %d resets", time.Since(start).Round(time.Second), m.Resets())
	if screenshot == "" {
		return nil
	}
	time.Sleep(2 * time.Second)
	p, err := filepath.Abs(screenshot)
	if err != nil {
		return err
	}
	return m.Screenshot(p)
}

func check(ctx context.Context, fw *machine.Firmware, o options) error {
	mctx, cancel := context.WithTimeout(ctx, 2*o.limit)
	defer cancel()
	m, err := machine.Start(mctx, fw, o.Options)
	if err != nil {
		return err
	}
	err = setup(mctx, m, o.screenshot)
	m.Quit()
	if err != nil {
		return fmt.Errorf("menu: %w", err)
	}
	start := time.Now()
	if err := machine.CheckSaving(ctx, fw, o.Options, o.limit); err != nil {
		return fmt.Errorf("saving: %w", err)
	}
	log.Printf("settings survive a reset: %s", time.Since(start).Round(time.Second))
	return nil
}

func list(data string) error {
	dirs, err := os.ReadDir(data)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, d := range dirs {
		if fw, err := machine.Load(data, d.Name()); err == nil {
			_, err = fmt.Fprintf(os.Stdout, "%-28s %-7s %s\n", fw.Name, fw.Config.Kind, fw.Config.Source)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func defaultData() string {
	if d := os.Getenv("STRIX_DATA"); d != "" {
		return d
	}
	d, err := os.UserCacheDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "strix-halo-bios-emulator")
}
