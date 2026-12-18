package main

import (
	"os"
	"strings"
	"time"
)

var lang = "en"

// setLang picks "tr" or "en" from OWN_UTILS_LANG or the config; "auto" means
// Turkish when it is the first macOS preferred language.
func setLang(cfg string) {
	if env := os.Getenv("OWN_UTILS_LANG"); env != "" {
		cfg = env
	}
	switch cfg {
	case "tr", "en":
		lang = cfg
		return
	}
	out, err := run(3*time.Second, "defaults", "read", "-g", "AppleLanguages")
	if err != nil {
		return
	}
	for _, l := range lines(out) {
		l = strings.Trim(l, `(),"' `)
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "tr") {
			lang = "tr"
		}
		return
	}
}

// T returns the Turkish or English text for the current language.
func T(tr, en string) string {
	if lang == "tr" {
		return tr
	}
	return en
}
