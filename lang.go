package main

import "encoding/json"

type language struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	S    []string `json:"s"`
}

var (
	languages []language
	words     map[string]string
	langID    string
)

func setLang(id string) {
	if languages == nil {
		b, _ := assets.ReadFile("assets/lang.json")
		json.Unmarshal(b, &languages)
	}
	words, langID = nil, id
	for _, l := range languages {
		if l.ID == id && id != "en" {
			words = map[string]string{}
			for i, s := range l.S {
				words[languages[0].S[i]] = s
			}
		}
	}
}

// tr returns the text in the chosen language, or the English text when there is no translation.
func tr(s string) string {
	if w, ok := words[s]; ok {
		return w
	}
	return s
}

func fontGroup(id string) string {
	switch id {
	case "zh", "zt", "th", "ar":
		return id
	case "fa":
		return "ar"
	}
	return ""
}
