package main

// language is the language of everything gitcon prints. The zero value is English.
type language int

const (
	english language = iota
	russian
)

// pick returns the variant of a text written in the chosen language.
func (l language) pick(en, ru string) string {
	if l == russian {
		return ru
	}
	return en
}

// takeLanguage removes the language flags from args and returns the language they
// ask for, the last one winning. It runs ahead of flag parsing so that help and
// argument errors are translated too.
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

// pluralRu picks the Russian noun form for n: 1 день, 2 дня, 5 дней.
func pluralRu(n int, one, few, many string) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return one
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return few
	}
	return many
}
