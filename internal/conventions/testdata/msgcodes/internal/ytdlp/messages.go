package ytdlp

type Code string

const (
	CodeUsed       Code = "used"
	CodeUnused     Code = "unused"
	CodeNoTemplate Code = "no_template"
	CodeNotInEnum  Code = "not_in_enum"
	CodeLong       Code = "long"
)

var templates = map[Code]string{
	CodeUsed:      "Line {line} is fine.",
	CodeUnused:    "Never sent.",
	CodeNotInEnum: "Missing from the spec.",
	CodeLong:      "No period here",
}
