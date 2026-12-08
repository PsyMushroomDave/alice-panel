## Alice Panel v0.6.0 + WLED-эмулятор

Первый публичный релиз проекта: веб-панель для Яндекс Станции и WLED-совместимый
контроллер кольца из 24 LED.

### Файлы релиза

- `alice-panel-station.tar` — архив панели (tar без сжатия: на колонке нет gunzip)
- `wled-station-arm64` — бинарь WLED-эмулятора

### Что нового

- **Яндекс Станция Миди** (`cucumber-dvt2`, Buildroot/Quasar) — полноценная поддержка наравне со Станцией 1
- **WLED-эмулятор**: HTTP JSON API WLED, Realtime UDP 21324, E1.31, Art-Net, mDNS, 40 эффектов, 26 палитр, 20 пресетов
- **Автоуступка кольца Алисе** — голос, нативная анимация прошивки и TTS-lease
- **Профили железа** `repo/profiles/station-1.json` и `midi.json`, установщик подставляет нужный автоматически
- **Цвет корпуса** определяется по модели, официальные рендеры колонки в карточке обзора
- **Интерфейс в стиле WLED**: тёмно-синяя палитра, бирюзово-фиолетовые акценты, пилюли-разделы, системные шрифты
- **Визуализация кольца**: 24 сегмента строятся по фактическому контуру панели и изгибаются на скруглениях
- **Проценты** на регуляторах яркости, скорости и интенсивности
- **Установщики**: `install.sh` (панель) и `install-wled.sh` (WLED), выбор профиля, `PANEL_COLOR`, `PANEL_PROFILE`

### Установка

```sh
# панель → http://IP:8080
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | sh

# WLED-эмулятор → http://IP/
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | sh
```

Подробно: [docs/INSTALL.md](https://github.com/PsyMushroomDave/alice-panel/blob/main/docs/INSTALL.md) ·
WLED: [docs/WLED.md](https://github.com/PsyMushroomDave/alice-panel/blob/main/docs/WLED.md)

### Благодарности

За основу панели взят проект [initialfox/yandex-station-1-panel](https://github.com/initialfox/yandex-station-1-panel).
