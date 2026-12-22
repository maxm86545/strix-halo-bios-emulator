# Эмулятор BIOS для Strix Halo

[English](README.md) | **Русский**

Открывает настоящий BIOS компьютеров на AMD Strix Halo (Ryzen AI Max и Max+) в браузере. Можно посмотреть настройки новой версии, не прошивая её.

Проверено 85 версий BIOS для 26 устройств 15 производителей, список — в [COMPATIBILITY.md](COMPATIBILITY.md).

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

## Запуск

**Прошивок здесь нет.** Скачайте BIOS для своего компьютера с сайта производителя. Подойдёт архив (zip, 7z, rar), exe, capsule или образ на 32 МБ. Распаковывать не нужно: эмулятор сам найдёт образ внутри, а программы производителя запускать не будет.

```sh
docker build -t strix-halo-bios-emulator .
docker run --rm -it -p 127.0.0.1:6080:6080 -v strix-bios:/data -v "$PWD":/bios:ro \
    strix-halo-bios-emulator run --listen 0.0.0.0:6080 /bios/BIOS.zip
```

Откройте <http://127.0.0.1:6080> и подождите, пока появится меню. Это занимает от 10 секунд до нескольких минут, экран при этом чёрный. Первый запуск самый долгий: BIOS несколько раз перезагружается.

- **Клавиатура:** щёлкните по экрану, и можно нажимать клавиши.
- **Мышь:** нажмите кнопку «Use mouse». Чтобы вернуть курсор, нажмите Esc. Мышь работает не во всех BIOS.
- **Настройки** сохраняются и остаются после перезапуска.
- **Время** в меню будет по UTC. Чтобы видеть своё, добавьте к `docker run` часовой пояс, например `-e TZ=Europe/Paris`.

### Команды

| | |
|---|---|
| `run ФАЙЛ` | запустить BIOS из файла |
| `run ИМЯ` | запустить его снова с сохранёнными настройками; с ключом `--fresh` — с заводскими |
| `check ФАЙЛ` | проверить, что меню открывается, а настройки сохраняются |
| `list` | показать имена уже запускавшихся BIOS |

Если в архиве несколько образов, выберите нужный ключом `--image`. Все ключи покажет команда `help`.

## Ограничения

- Проверить, удачно ли обновится BIOS на вашем компьютере, нельзя: процесс обновления и восстановление не эмулируются.
- Температуры, напряжения и тайминги памяти в меню не ваши. Они сняты с одной платы с Ryzen AI Max+ 395 и 128 ГБ памяти.
- Видеокарты Radeon, NPU, USB4 и сети нет. Связанные с ними настройки могут не показываться или не работать.
- Эмулятор сделан только для BIOS, на запуск Windows и Linux он не рассчитан.

## Как это работает

BIOS для Strix Halo не запускается в QEMU: там нет нужного ему железа AMD. [Патч](qemu/strix.patch) добавляет это железо в упрощённом виде, а в [таблицах](internal/assets/regs) записано, что оно отвечает.

В компьютере код BIOS загружает процессор безопасности (PSP). Здесь это делает программа: достаёт код из образа, кладёт в память и запускает ядра. Файл прошивки она не меняет, но несколько мест правит в памяти, иначе BIOS может зависнуть.

## Лицензия

MIT, кроме [`qemu/strix.patch`](qemu/strix.patch). Подробности, права производителей и товарные знаки — в [LICENSE](LICENSE).

При сборке Docker скачивает [QEMU](https://www.qemu.org) (GPL-2.0), [noVNC](https://github.com/novnc/noVNC) (MPL-2.0) и [UEFI Shell](https://github.com/pbatard/UEFI-Shell) (BSD-2-Clause-Patent).
