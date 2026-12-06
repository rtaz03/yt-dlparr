package fixture

import "fmt"

type UserError string

func (e UserError) Error() string { return string(e) }

type FieldErrors map[string]string

func (f FieldErrors) set(field string, msg UserError) { f[field] = string(msg) }

const (
	good          UserError = "Enter a video URL."
	noPeriod      UserError = "Enter a video URL"
	threeSentence UserError = "One. Two. Three."
	tooLong       UserError = "This message keeps going with one word after another after another until it is well past the twenty five word limit for messages, and then some more."
)

func messages(errs FieldErrors, n int, kind string) UserError {
	errs.set("a", "Fine as it is.")
	errs.set("b", UserError(fmt.Sprintf("No save folder is configured for %s", kind)))
	errs.set("c", "Can't embed a thumbnail in "+UserError(kind)+".")
	if n > 0 {
		return "Returned without a period"
	}
	return good
}
