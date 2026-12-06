package fixture

type CreateJobRequest struct {
	Cookies *string `json:"cookies,omitempty"`
}

type Job struct {
	ID         string   `json:"id"`
	UseCookies bool     `json:"useCookies"`
	Session    string   `json:"cookies"`
	Children   []Nested `json:"children"`
}

type Nested struct {
	SessionCookie string `json:"sessionCookie"`
}

type CreateJob201JSONResponse Job
