# Embedded data

The values come from one board: Ryzen AI Max+ 395, 128 GB.

| File | What it is |
|---|---|
| `regs/platform.regs` | CPUID, MSR, SMN registers, PCI BAR sizes, GPIO |
| `regs/base.regs` | hardware answers common to all firmware |
| `regs/insyde.regs`, `regs/hp.regs`, `regs/quirks.regs` | additions for some firmware |
| `pci-config.txt.gz` | PCI configuration space, serial numbers are zeroed |
| `iommu.hex` | IOMMU registers |
| `apob.bin.gz` | APOB, the description of memory that the PSP leaves in DRAM, without training results |
| `psp-hob.hex` | data of the boot loader at `0x7D700000` |
| `ecram.hex` | embedded controller RAM: temperatures, fans, version |
| `disks/*.nsh` | [UEFI Shell](https://github.com/pbatard/UEFI-Shell) scripts: open setup on Lenovo, check that NVRAM is saved |

There is no vendor firmware here, and pull requests with it are not accepted.
