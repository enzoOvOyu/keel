package cmdb

import (
	"bytes"
	_ "embed"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"sync"
)

//go:embed observation-schema.json
var observationSchemaJSON []byte
var observationSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(observationSchemaJSON))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	compiler.UseLoader(noSchemaFetch{})
	if err = compiler.AddResource("https://keel.invalid/observations", value); err != nil {
		return nil, err
	}
	return compiler.Compile("https://keel.invalid/observations")
})
