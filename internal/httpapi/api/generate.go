package api

//go:generate go -C ../../../tools tool oapi-codegen -config ../internal/httpapi/api/oapi-codegen.yaml -o ../internal/httpapi/api/api.gen.go ../api/openapi.yaml
//go:generate go -C ../../../tools tool policygen -spec ../api/openapi.yaml -out ../internal/httpapi/api/policy.gen.go -package api
