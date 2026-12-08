package main

// i18n provides Russian translations for effects and palettes.
// The language is controlled by cfg.Language ("en" or "ru").

var effectNamesRU = map[string]string{
	"Solid":           "Сплошной",
	"Breathe":         "Дыхание",
	"Blink":           "Мигание",
	"Wipe":            "Шторка",
	"Wipe Random":     "Случ. шторка",
	"Sweep":           "Метательное",
	"Dynamic":         "Динамика",
	"Colorloop":       "Цветовой цикл",
	"Rainbow":         "Радуга",
	"Scan":            "Сканер",
	"Dual Scan":       "Двойной сканер",
	"Theater":         "Театр",
	"Theater Rainbow": "Театр радуга",
	"Running":         "Бегущая волна",
	"Saw":             "Пила",
	"Twinkle":         "Мерцание",
	"Dissolve":        "Растворение",
	"Sparkle":         "Искрение",
	"Sparkle Rainbow": "Искр. радуга",
	"Strobe":          "Стробоскоп",
	"Bouncing Balls":  "Прыгающие шары",
	"Sinelon":         "Синелон",
	"Plasma":          "Плазма",
	"Ripple":          "Волна",
	"Flow":            "Поток",
	"Meteor":          "Метеор",
	"Chase":           "Погония",
	"Chase Rainbow":   "Погония радуга",
	"Rainbow Runner":  "Бегущая радуга",
	"Fire":            "Огонь",
	"Rain":            "Дождь",
	"Aurora":          "Аврора",
	"Candle":          "Свеча",
	"Lava":            "Лава",
	"Comet":           "Комета",
	"Gradient":        "Градиент",
	"Pride":           "Гאווה",
	"Sunset":          "Закат",
	"Ocean":           "Океан",
	"Nebula":          "Туманность",
}

var paletteNamesRU = map[string]string{
	"Default":    "По умолчанию",
	"Rainbow":    "Радуга",
	"Ocean":      "Океан",
	"Lava":       "Лава",
	"Forest":     "Лес",
	"Sunset":     "Закат",
	"Aurora":     "Аврора",
	"Party":      "Вечеринка",
	"Cloud":      "Облако",
	"Fire":       "Огонь",
	"Retro":      "Ретро",
	"Candy":      "Конфетти",
	"Neon":       "Неон",
	"Pastel":     "Пастель",
	"Ice":        "Лёд",
	"Ember":      "Уголи",
	"Sakura":     "Сакура",
	"Cyberpunk":  "Киберпанк",
	"Deep Sea":   "Глубокое море",
	"Peach":      "Персик",
	"Mint":       "Мята",
	"Galaxy":     "Галактика",
	"Autumn":     "Осень",
	"Mono":       "Монохром",
	"Warm White": "Тёплый белый",
	"Cool White": "Холодный белый",
}

func translateEffect(name string) string {
	if globalCfg != nil && globalCfg.Language == "ru" {
		if ru, ok := effectNamesRU[name]; ok {
			return ru
		}
	}
	return name
}

func translatePalette(name string) string {
	if globalCfg != nil && globalCfg.Language == "ru" {
		if ru, ok := paletteNamesRU[name]; ok {
			return ru
		}
	}
	return name
}

func translateEffects(list []string) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = translateEffect(n)
	}
	return out
}

func translatePalettes(list []string) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = translatePalette(n)
	}
	return out
}
