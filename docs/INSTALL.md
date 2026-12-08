# Подробная инструкция по установке Alice Panel

Пошагово: от «есть колонка» до открытой панели в браузере. Инструкция рассчитана на **Яндекс Станцию 1** (Android) и **Станцию Миди** (Buildroot/Quasar), но подойдёт и для других aarch64-станций с root.

---

## 0. Что понадобится

- Колонка с **root**
- Компьютер (Windows / macOS / Linux) с SSH-клиентом
- Одна сеть Wi-Fi/LAN у колонки и компьютера
- ~10 МБ свободного места на колонке

Проверить, что всё получится, можно заранее: если вы уже заходите на колонку по SSH — можно начинать сразу с шага 3.

---

## 1. Root на колонке

Без root панель не установить: она пишет бинарь в `/data/local` (Android) или `/usr/local` (Buildroot) и запускает процесс.

Инструкции по root для Станции 1 — в теме 4PDA:
<https://4pda.to/forum/index.php?showtopic=1128279&view=findpost&p=145630158>

Для Станции Миди root обычно уже есть в прошивке (Buildroot), нужно только включить SSH.

---

## 2. Узнать IP колонки

**Способ 1 — приложение «Дом с Алисой»:** карточка устройства → «Настройки» → «Информация об устройстве» → IP.

**Способ 2 — роутер:** список клиентов, ищите `Yandex-Station-*`.

**Способ 3 — если уже есть SSH:** `ip -4 addr show` на самой колонке.

Дальше во всех командах вместо `IP` подставляйте свой адрес, например `192.168.1.104`.

---

## 3. Включить SSH

### Станция Миди (Buildroot)

SSH (dropbear) обычно слушает **2222** и пускает root по ключу или паролю:

```sh
ssh -p 2222 root@IP
```

### Станция 1 (Android)

Нужен root и включённый dropbear. Если SSH ещё нет, поставьте dropbear через `apkg` (или используйте ADB — команды те же, просто через `adb shell`).

Заходить можно так:

```sh
ssh -p 2222 root@IP
# или
adb connect IP:5555 && adb shell
```

---

## 4. Установка одной командой

На колонке (по SSH) выполните:

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | sh
```

Что произойдёт:

1. Скрипт определит платформу:
   - есть `/system/bin/linker64` → **Android** → `/data/local/alice-panel`
   - иначе → **Buildroot** → `/usr/local/alice-panel`
2. Скачает `alice-panel-station.tar` из последнего релиза.
3. Остановит старую версию (если была) и распакует новую.
4. Подставит профиль железа под модель (`repo/profiles/station-1.json` или `midi.json`).
5. Поставит `apkg` и `zsh`, если их ещё нет.
6. Создаст `start.sh` и запустит панель.
7. Проверит `/api/health` и напечатает адрес.

Ожидаемый вывод:

```text
==> Alice Panel · Яндекс Станция
    flavor=buildroot repo=PsyMushroomDave/alice-panel tag=latest
==> скачиваю пакет…
==> распаковываю в /usr/local/alice-panel
    профиль: /usr/local/alice-panel/repo/profiles/midi.json
==> apkg + zsh
    ok zsh 5.9
==> запуск
==> панель запущена
    открой в браузере (та же Wi‑Fi, что и колонка):
    http://192.168.1.104:8080
```

### Если `curl` нет

На некоторых прошивках curl отсутствует. Используйте wget:

```sh
wget --no-check-certificate -O - https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | sh
```

Или скачайте `install.sh` на компьютер, залейте на колонку и запустите:

```sh
# с компьютера
scp -P 2222 install.sh root@IP:/data/local/tmp/
# на колонке
sh /data/local/tmp/install.sh
```

### Если нужна конкретная версия или цвет

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | \
  PANEL_TAG=v0.6.0 PANEL_COLOR=white sh
```

Цвет влияет только на картинку колонки в «Обзоре» (`graphite` / `white`). По умолчанию определяется по модели.

---

## 4.1. WLED-эмулятор (второй компонент)

Кольцо из 24 LED можно отдать WLED-совместимому контроллеру — тогда панель
покажет страницу WLED во вкладке «Подсветка».

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | sh
```

Скрипт поставит `wled-station-arm64` в `/data/opt/wled` (buildroot) или
`/data/local/wled` (Android), создаст `config.json` и скрипты управления,
запустит эмулятор и проверит `/json/info`.

Опции: `WLED_PORT` (80), `WLED_NAME`, `WLED_LEDS` (24), `WLED_COLOR`,
`WLED_TAG`, `WLED_DIR`.

Проверка:

```sh
curl -s http://127.0.0.1/json/info
curl -s http://IP/
```

Управление:

```sh
/data/opt/wled/start.sh
/data/opt/wled/status.sh
/data/opt/wled/stop.sh      # вернуть кольцо прошивке Алисы
```

Подробно: [WLED.md](WLED.md).

---

## 5. Проверка

На колонке:

```sh
curl -s http://127.0.0.1:8080/api/health
```

Должен ответить JSON:

```json
{
  "ok": true,
  "version": "0.6.0",
  "device": "cucumber-dvt2",
  "model": "Cucumber DVT2",
  "platform": "yandexstation",
  "flavor": "buildroot"
}
```

В браузере на компьютере или телефоне (та же сеть):

```text
http://IP:8080
```

---

## 6. Управление

| Действие | Команда |
|---|---|
| Перезапуск | `sh /usr/local/alice-panel/start.sh` (или `/data/local/alice-panel/start.sh`) |
| Остановка | `killall alice-httpd` (если нет — `kill $(pgrep alice-httpd)`) |
| Лог | `tail -f /usr/local/alice-panel/httpd.log` |
| Версия | `cat /usr/local/alice-panel/VERSION` |
| Порт | `-listen 0.0.0.0:8080` в `start.sh` |

### Автозапуск при загрузке

По умолчанию панель **не** прописывается в автозагрузку — чтобы ничего не сломать в прошивке. Варианты:

- Android: добавьте строку `sh /data/local/alice-panel/start.sh` в `/data/adb/service.d/…` (Magisk) или в `install-recovery.sh`, если он у вас используется.
- Buildroot: положите вызов в `/etc/init.d/` или `rc.local` своей прошивки.

---

## 7. Обновление

Два способа:

1. **Из интерфейса:** в панели появится баннер «Доступно обновление» → кнопка **Обновить**. Панель сама скачает релиз и перезапустится.
2. **Повторный install.sh:** `curl … | sh` — установит последнюю версию поверх.

Обновление не трогает ваш `repo/station-profile.json`, но перезаписывает бинарь и фронтенд.

---

## 8. Удаление

```sh
killall alice-httpd 2>/dev/null || pkill alice-httpd
rm -rf /data/local/alice-panel    # Android
rm -rf /usr/local/alice-panel     # Buildroot
```

`apkg` и `zsh` остаются — их можно удалить отдельно:

```sh
apkg remove zsh
```

---

## 9. Частые проблемы

| Симптом | Причина | Решение |
|---|---|---|
| `curl: (60) SSL certificate problem` | нет CA-бандла | добавьте `-k` |
| `curl: command not found` | нет curl в прошивке | используйте `wget --no-check-certificate` |
| `==> не ответил /api/health` | процесс упал | `tail -50 <панель>/httpd.log` |
| Порт 8080 занят | другой сервис | `PANEL_LISTEN=0.0.0.0:8081 sh install.sh` |
| Пустые поля в «Обзоре» | нет профиля | положите свой `repo/station-profile.json`, см. `docs/PROFILE.md` |
| WLED-вкладка пустая | WLED не отвечает | `curl http://IP/json/info`; без WLED на Станции 1 — режим `led_util` |
| Терминал не подключается | нет PTY/шелла | проверьте `-shell`, по умолчанию ищется `zsh`, иначе `/bin/sh` |

---

## 10. Что внутри архива релиза

```
alice-httpd              бинарь под aarch64 (статический, без зависимостей)
index.html, assets/      собранный фронтенд
repo/station-profile.json  профиль по умолчанию
repo/profiles/           профили: station-1.json, midi.json
VERSION                  версия панели
```

Архив — обычный **tar без сжатия**: на станции нет `gunzip`, а `tar -xf` есть везде.
