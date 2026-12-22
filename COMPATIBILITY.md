# Tested firmware

Every version below was started from its factory state: **the setup menu opens, and a variable written to NVRAM, where the settings are kept,
survives a reset**. Other versions are not tested.

## AMI

Aptio Setup, or the vendor's own shell on top of it (ASUS, Minisforum). Keys: Delete, F2.

| Product | Tested versions |
|---|---|
| FEVM FAEX1 | 1.02c, 1.03, 1.06, 1.11, 1.11K |
| FEVM FAEX2 | 1.11, 1.11K |
| FEVM FA-EX9 | 3.03 |
| ASRock Industrial AI BOX-A395 | P1.30, P1.40, P1.50 |
| ASUS ROG Flow Z13 (GZ302EA) | 303, 304, 306, 308, 311, 314 |
| ASUS ROG Flow Z13 (GZ302EAC) | 301, 303, 304 |
| ASUS ProArt PX13 (HN7306EAC) | 304, 305, 307, 310, 314 |
| ASUS TUF Gaming A14 (FA401EA) | 301, 304, 307, 308 |
| AYANEO NEXT 2 | 1.02b |
| Bosgame M5 | 1.07, 1.09, 1.10 |
| Corsair AI Workstation 300 | 3.06 |
| GEEKOM A9 Mega | 0.09, 0.13 |
| GMKtec EVO-X2 | 1.04, 1.05 20250606, 1.05 20250716, 1.05 20250729, 1.09, 1.11, 1.12, 1.13 |
| GPD WIN 5 | 2.25, 2.29 |
| Minisforum MS-S1 MAX | 1.05, 1.06, 1.08, 1.09, 1.11, 1.12, 1.13 and GGH 2.03, 2.04, 2.05 |
| Minisforum N5 MAX | SHNAA 1.04, SHNAB 1.00 |
| Minix ER939-AI | 3.06 |
| Minix ER939-AI Pro | 1.11 |
| Sixunited AXB35 | 1.06, 3.04 |

Bosgame M5, Corsair, FA-EX9, GMKtec EVO-X2 and Minix share the Sixunited AXB35 board; their firmware differs.

## Insyde

Key: F2. Lenovo often misses it, so the emulator opens the menu through the UEFI variable `OsIndications` with a small helper disk; with `--disk`
you have to press F2 yourself.

| Product | Tested versions |
|---|---|
| Framework Desktop, Ryzen AI Max 300 | 3.02, 3.03, 3.04, 3.05, 3.06 |
| Framework Desktop, Ryzen AI Max PRO 400 | 3.00 |
| Lenovo Legion 7a / R9000X 15ASH11 | UACN22WW, UACN23WW, UACN26WW, UACN28WW |
| Lenovo Yoga Pro 7a 15ASH11 | UKCN16WW, UKCN18WW, UKCN19WW, UKCN20WW, UKCN26WW |

## HP

Key: F10; inside the menu it means "save and exit". Red lines about "Manufacturing Program Mode" are expected: the image has no serial numbers of
a real board.

| Product | Tested versions |
|---|---|
| HP Z2 Mini G1a | 01.02.02, 01.05.02, 01.08.00 |
| HP ZBook Ultra G1a 14" | 01.01.02, 01.04.05, 01.07.03 |
| HP ZBook Ultra G3a 16", Ryzen AI Max 400 | 01.01.07, 01.01.10 |
