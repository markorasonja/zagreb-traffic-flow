package city

import (
	"bytes"
	_ "embed"
)

//go:embed zagreb.gob.gz
var zagreb []byte

// Zagreb returns the prepared model of the city.
func Zagreb() (*City, error) {
	return Read(bytes.NewReader(zagreb))
}
