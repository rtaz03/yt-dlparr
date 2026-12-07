module github.com/rtaz03/yt-dlparr

go 1.27

toolchain go1.27.4

ignore ./web/node_modules

require (
	github.com/google/uuid v1.6.0
	github.com/oapi-codegen/runtime v1.10.0
	github.com/stretchr/testify v1.12.1
	go.uber.org/goleak v1.3.0
	go.yaml.in/yaml/v3 v3.0.5
)

require github.com/apapsch/go-jsonmerge/v2 v2.0.0 // indirect
