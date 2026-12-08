## Alice Panel v0.6.0

Первая публичная сборка после форка: поддержка Станции Миди, новый интерфейс и визуализация подсветки.

### Что нового

- **Яндекс Станция Миди** (`cucumber-dvt2`, Buildroot/Quasar) — полноценная поддержка наравне со Станцией 1
- **Профили железа** `repo/profiles/station-1.json` и `midi.json`, установщик подставляет нужный автоматически
- **Цвет корпуса** определяется по модели, официальные рендеры колонки в карточке обзора
- **Интерфейс в стиле WLED**: тёмно-синяя палитра, бирюзово-фиолетовые акценты, пилюли-разделы, системные шрифты (без Google Fonts)
- **Подсветка**: страница WLED во фрейме; кольцо из 24 LED строится по фактическому контуру панели с субпиксельной точностью и изгибается на скруглениях
- **Проценты** на регуляторах яркости, скорости и интенсивности (точное значение 0…255 — в подсказке)
- **Установщик**: `killall`/`pkill`, выбор профиля, `PANEL_COLOR`, `PANEL_PROFILE`, корректный рестарт

### Установка

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | sh
```

Подробно: [docs/INSTALL.md](https://github.com/PsyMushroomDave/alice-panel/blob/main/docs/INSTALL.md)

### Файлы

- `alice-panel-station.tar` — архив для установки (tar без сжатия: на колонке нет gunzip)

### Благодарности

За основу взят проект [initialfox/yandex-station-1-panel](https://github.com/initialfox/yandex-station-1-panel).
