package locale

import (
	"errors"
	"fmt"
	"strings"
)

type Language string

const (
	English     Language = "en"
	Traditional Language = "zh-Hant"
	Simplified  Language = "zh-Hans"
)

func FromSystem(tag string) Language {
	tag = strings.ToLower(tag)
	switch {
	case strings.HasPrefix(tag, "zh-hant"), tag == "zh-tw", tag == "zh-hk", tag == "zh-mo":
		return Traditional
	case tag == "zh", strings.HasPrefix(tag, "zh-"):
		return Simplified
	default:
		return English
	}
}

type Text [3]string

func (text Text) In(language Language) string {
	switch language {
	case Traditional:
		return text[1]
	case Simplified:
		return text[2]
	default:
		return text[0]
	}
}

func (text Text) Error() string { return text.In(English) }

func (text Text) Replace(old, replacement string) Text {
	for index, value := range text {
		text[index] = strings.ReplaceAll(value, old, replacement)
	}
	return text
}

func Plain(text string) Text { return Text{text, text, text} }

func Format(pattern Text, values ...any) Text {
	args := make([]any, len(values))
	for index := range pattern {
		for arg, value := range values {
			args[arg] = value
			if text, ok := value.(Text); ok {
				args[arg] = text[index]
			}
		}
		pattern[index] = fmt.Sprintf(pattern[index], args...)
	}
	return pattern
}

func ErrorText(err error) Text {
	if err == nil {
		return Text{}
	}
	var text Text
	if errors.As(err, &text) {
		return text
	}
	return Plain(err.Error())
}

type Builder [3]strings.Builder

func (builder *Builder) Write(text Text) {
	for index, value := range text {
		builder[index].WriteString(value)
	}
}

func (builder *Builder) Text() (text Text) {
	for index := range builder {
		text[index] = builder[index].String()
	}
	return text
}
