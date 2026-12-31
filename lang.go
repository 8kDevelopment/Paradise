package main

import (
	_ "embed"
	"encoding/json"
)

// The texts are English in the pages. words holds the translations, by language and English text.

//go:embed lang.json
var langJSON []byte

var words = func() (w map[string]map[string]string) { must(json.Unmarshal(langJSON, &w)); return }()

var languages = [][2]string{{"en", "English"}, {"es", "Español"}, {"fr", "Français"}, {"de", "Deutsch"}, {"it", "Italiano"}, {"pt", "Português (Brasil)"}, {"pp", "Português (Portugal)"}, {"nl", "Nederlands"}, {"pl", "Polski"}, {"ro", "Română"},
	{"tr", "Türkçe"}, {"ca", "Català"}, {"gl", "Galego"}, {"ru", "Русский"}, {"uk", "Українська"}, {"zh", "简体中文"}, {"zt", "繁體中文"}, {"th", "ไทย"}, {"ar", "العربية"}, {"fa", "فارسی"}, {"ja", "日本語"}, {"ko", "한국어"}, {"vi", "Tiếng Việt"}}
