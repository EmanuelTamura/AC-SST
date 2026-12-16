// Package api embebe la especificación OpenAPI de la API REST de AC-SST.
package api

import _ "embed"

//go:embed openapi.yaml
var OpenAPI []byte
