package ytdlp

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
)

var (
	placeholder     = regexp.MustCompile(`\{([A-Za-z0-9]+)\}`)
	errParamNotText = errors.New("a message param must be a string or a whole number")
)

type Param struct {
	text     string
	number   int
	isNumber bool
}

func Text(s string) Param { return Param{text: s} }

func Number(n int) Param { return Param{number: n, isNumber: true} }

func (p Param) Number() (int, bool) { return p.number, p.isNumber }

func (p Param) String() string {
	if p.isNumber {
		return strconv.Itoa(p.number)
	}
	return p.text
}

func (p Param) MarshalJSON() ([]byte, error) {
	if p.isNumber {
		return []byte(strconv.Itoa(p.number)), nil
	}
	return json.Marshal(p.text)
}

func (p *Param) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(b, []byte(`"`)) {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*p = Text(s)
		return nil
	}
	n, err := strconv.Atoi(string(b))
	if err != nil {
		return errParamNotText
	}
	*p = Number(n)
	return nil
}

type Params map[string]Param

type UserError struct {
	Code   Code   `json:"code"`
	Params Params `json:"params,omitempty"`
}

func (e UserError) Error() string { return e.Detail() }

func (e UserError) Is(target error) bool {
	t, ok := target.(UserError)
	return ok && t.Code == e.Code
}

func (e UserError) IsZero() bool { return e.Code == "" }

func (e UserError) Detail() string {
	return placeholder.ReplaceAllStringFunc(templates[e.Code], func(m string) string {
		if p, ok := e.Params[m[1:len(m)-1]]; ok {
			return p.String()
		}
		return m
	})
}

func (e UserError) Clone() UserError {
	e.Params = maps.Clone(e.Params)
	return e
}

func TemplateParams(tmpl string) []string {
	var names []string
	for _, m := range placeholder.FindAllStringSubmatch(tmpl, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	return names
}

func Codes() []Code {
	return slices.Sorted(maps.Keys(templates))
}

func (f FieldErrors) set(field string, msg UserError) { f[field] = msg }

func (f FieldErrors) Details() map[string]string {
	out := make(map[string]string, len(f))
	for k, v := range f {
		out[k] = v.Detail()
	}
	return out
}
