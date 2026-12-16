package metrics

import (
	"encoding/json"
	"testing"
)

func TestMeasurementDistinguishesValidZeroFromUnavailable(t *testing.T) {
	zero := Available(0.0)
	unavailable := Unavailable[float64]("provider unsupported")

	zeroJSON, err := json.Marshal(zero)
	if err != nil {
		t.Fatal(err)
	}
	if string(zeroJSON) != `{"value":0,"available":true}` {
		t.Fatalf("valid zero was not preserved: %s", zeroJSON)
	}

	unavailableJSON, err := json.Marshal(unavailable)
	if err != nil {
		t.Fatal(err)
	}
	if string(unavailableJSON) != `{"available":false,"reason":"provider unsupported"}` {
		t.Fatalf("unavailable value was not explicit: %s", unavailableJSON)
	}
}
