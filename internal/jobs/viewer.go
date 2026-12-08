package jobs

type Viewer struct {
	User string
	all  bool
}

var Anyone = Viewer{all: true}

func (v Viewer) Sees(owner string) bool {
	return v.all || owner != "" && owner == v.User
}
