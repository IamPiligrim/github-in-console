package main

import "fmt"

type language int

const (
	english language = iota
	russian
)

func (l language) pick(en, ru string) string {
	if l == russian {
		return ru
	}
	return en
}

func (l language) sprintf(en, ru string, args ...any) string {
	return fmt.Sprintf(l.pick(en, ru), args...)
}

func (l language) errorf(en, ru string, args ...any) error {
	return fmt.Errorf(l.pick(en, ru), args...)
}

func takeLanguage(args []string) (lang language, rest []string) {
	for _, arg := range args {
		switch arg {
		case "-en", "--en":
			lang = english
		case "-ru", "--ru":
			lang = russian
		default:
			rest = append(rest, arg)
		}
	}
	return lang, rest
}

func pluralRu(n int, one, few, many string) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return one
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return few
	}
	return many
}
