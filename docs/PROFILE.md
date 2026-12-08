# Профиль железа (station-profile.json)

Панель показывает модель, SoC, I2C, разделы и версии Quasar не «из головы», а из файла
`<панель>/repo/station-profile.json`. Для популярных моделей профили уже лежат в
`repo/profiles/`, установщик сам подставляет нужный.

## Готовые профили

| Файл | Устройство |
|---|---|
| `repo/profiles/station-1.json` | Яндекс Станция 1 (`tulip-d1`, Android) |
| `repo/profiles/midi.json` | Яндекс Станция Миди (`cucumber-dvt2`, Buildroot) |

## Как подставить свой

1. Возьмите ближайший профиль из `repo/profiles/`.
2. Поправьте поля (список ниже).
3. Положите файл на колонку:

```sh
cp my-profile.json /usr/local/alice-panel/repo/station-profile.json   # Миди
cp my-profile.json /data/local/alice-panel/repo/station-profile.json   # Станция 1
sh /usr/local/alice-panel/start.sh
```

Или при установке:

```sh
PANEL_PROFILE=/data/local/tmp/my-profile.json sh install.sh
```

## Поля

| Поле | Что это | Пример |
|---|---|---|
| `model_retail` | название для людей | `Яндекс Станция Миди` |
| `model` | внутреннее имя | `Cucumber DVT2` |
| `device` | код устройства | `cucumber-dvt2` |
| `platform` | платформа | `yandexstation` |
| `os`, `android`, `sdk` | система | `Buildroot · Quasar`, `—` |
| `soc`, `board`, `hardware` | железо | `Amlogic A5 (meson)` |
| `cpu.cores`, `cpu.name`, `cpu.freqs_khz` | CPU | `4`, `Cortex-A55`, `[…, 2016000]` |
| `memory.total_kb`, `memory.total_human` | RAM | `997788`, `974 МБ` |
| `storage_partitions` | разделы | `["mmcblk0p1 4 МБ", …]` |
| `i2c` | шина I2C | `[{"addr":"1-0012","name":"aw96105"}]` |
| `amplifiers`, `sound_cards`, `inputs` | звук и входы | `2× FS2105 (I2S)` |
| `thermal.soc_thermal_c` | температура | `55` |
| `modules` | модули ядра | `["quasar_led_ring", …]` |
| `quasar.*` | версии и роли Quasar | `0.369.1.46…` |
| `ssh.port`, `ssh.banner` | доступ | `2222`, `dropbear` |
| `glagol.port` | порт Glagol | `1961` |
| `services` | занятые порты | `{"wled":80,"panel":8080}` |
| `bins` | установленные утилиты | `{"zsh":"/opt/bin/zsh"}` |
| `color` | цвет корпуса (необязательно) | `graphite` / `white` |

## Как снять профиль со своей колонки

Почти всё лежит в `/proc` и `/sys`:

```sh
cat /proc/cpuinfo        # модель CPU, ядра
cat /proc/meminfo        # MemTotal
ls /sys/bus/i2c/devices  # I2C
cat /proc/modules        # модули ядра
df -h                    # разделы
uname -a                 # ядро
cat /system/vendor/quasar/version_full 2>/dev/null
```

Значения `model_retail`, `board`, `soc` удобнее взять из своей модели и вписать руками.
Пустые и отсутствующие поля панель просто не покажет — сломать ничего нельзя.

## Цвет корпуса

Определяется по цепочке:

1. флаг запуска `-color graphite|white`
2. поле `color` в профиле
3. переменная окружения `PANEL_STATION_COLOR`
4. по модели (сейчас: все поддерживаемые → `graphite`)

Если ничего не подошло — используется `graphite`. Неизвестное значение безопасно падает в `graphite`.
