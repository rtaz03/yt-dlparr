package ytdlp

type UserError string

func (e UserError) Error() string { return string(e) }

func (f FieldErrors) set(field string, msg UserError) { f[field] = string(msg) }
