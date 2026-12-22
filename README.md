# Strix Halo BIOS emulator

**English** | [Русский](README.ru.md)

Opens the real BIOS of AMD Strix Halo computers (Ryzen AI Max and Max+) in your browser. See the settings of a new version without flashing it.

85 BIOS versions for 26 products from 15 vendors are tested, see [COMPATIBILITY.md](COMPATIBILITY.md).

<table>
  <tr>
    <td width="50%" valign="top" align="center"><b>FEVM FAEX1</b><br><a href="docs/screenshots/fevm-faex1.png"><img src="docs/screenshots/fevm-faex1.png" width="100%" alt="FEVM FAEX1"></a></td>
    <td width="50%" valign="top" align="center"><b>Framework Desktop</b><br><a href="docs/screenshots/framework-desktop.png"><img src="docs/screenshots/framework-desktop.png" width="100%" alt="Framework Desktop"></a></td>
  </tr>
  <tr>
    <td width="50%" valign="top" align="center"><b>HP Z2 Mini G1a</b><br><a href="docs/screenshots/hp-z2-mini-g1a.png"><img src="docs/screenshots/hp-z2-mini-g1a.png" width="100%" alt="HP Z2 Mini G1a"></a></td>
    <td width="50%" valign="top" align="center"><b>Lenovo Legion 7a</b><br><a href="docs/screenshots/lenovo-legion-7a.png"><img src="docs/screenshots/lenovo-legion-7a.png" width="100%" alt="Lenovo Legion 7a"></a></td>
  </tr>
</table>

## Run

**No firmware is included.** Download the BIOS for your computer from its vendor: an archive (zip, 7z, rar), exe, capsule or a 32 MB image. There
is no need to unpack it: the emulator finds the image inside and never starts vendor programs.

```sh
docker build -t strix-halo-bios-emulator .
docker run --rm -it -p 127.0.0.1:6080:6080 -v strix-bios:/data -v "$PWD":/bios:ro \
    strix-halo-bios-emulator run --listen 0.0.0.0:6080 /bios/BIOS.zip
```

Open <http://127.0.0.1:6080> and wait for the menu. It takes from 10 seconds to a few minutes, the screen is black meanwhile. The first
start is the longest: the BIOS restarts several times.

- **Keyboard:** click the screen and type.
- **Mouse:** press "Use mouse". Press Esc to get your cursor back. Not every BIOS supports a mouse.
- **Settings** are saved and stay after a restart.
- **Time** in the menu is UTC. To see yours, add a time zone to `docker run`, for example `-e TZ=Europe/Paris`.

### Commands

| | |
|---|---|
| `run FILE` | start a BIOS from a file |
| `run NAME` | start it again with the saved settings, or with the factory ones if you add `--fresh` |
| `check FILE` | check that the menu opens and settings are saved |
| `list` | names of the BIOSes you have already started |

If an archive has several images, choose one with `--image`. `help` prints all flags.

## Limitations

- It cannot tell whether a BIOS update will succeed on your computer: updating and recovery are not emulated.
- Temperatures, voltages and memory timings in the menu are not yours. They come from one board with a Ryzen AI Max+ 395 and 128 GB of memory.
- There is no Radeon, NPU, USB4 or network. Settings that depend on them may be missing or do nothing.
- The emulator is made for the BIOS only, not for running Windows or Linux.

## How it works

A Strix Halo BIOS does not start in QEMU: the AMD hardware it needs is missing. The [patch](qemu/strix.patch) adds this hardware in a simplified
form, and the [tables](internal/assets/regs) say what it answers.

In a computer the BIOS code is loaded by the security processor (PSP). Here the program does it: takes the code from the image, puts it in memory
and starts the cores. It does not change the firmware file, but patches a few places in memory, otherwise the BIOS may hang.

## License

MIT, except [`qemu/strix.patch`](qemu/strix.patch). Details, vendor rights and trademarks: [LICENSE](LICENSE).

The Docker build downloads [QEMU](https://www.qemu.org) (GPL-2.0), [noVNC](https://github.com/novnc/noVNC) (MPL-2.0) and
[UEFI Shell](https://github.com/pbatard/UEFI-Shell) (BSD-2-Clause-Patent).
