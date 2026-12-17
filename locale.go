package main

// Set once before opening the window; workers only read the selected language.
var chineseUI bool

func isChineseLanguage(lang uint16) bool { return lang & 0x03ff == 0x0004 }

func tr(zh, en string) string {
	if chineseUI { return zh }
	return en
}
