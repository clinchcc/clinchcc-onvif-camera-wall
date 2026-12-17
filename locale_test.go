package main

import "testing"

func TestDisplayLanguage(t *testing.T) {
	for _, lang := range []uint16{0x0804, 0x0404, 0x0c04, 0x1004, 0x1404} {
		if !isChineseLanguage(lang) { t.Fatalf("%04x should use Chinese", lang) }
	}
	for _, lang := range []uint16{0, 0x0409, 0x0809, 0x0411, 0x040c} {
		if isChineseLanguage(lang) { t.Fatalf("%04x should use English", lang) }
	}
}
