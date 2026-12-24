package bounds

import (
	"math"
	"testing"
)

func TestClamp(t *testing.T) {
	type part struct {
		Size  float64
		Used  *float64
		Limit [2]float64
	}
	used := -1e300
	value := struct {
		Parts []part
		None  *part
		Name  string
	}{Parts: []part{{Size: 1e300, Used: &used, Limit: [2]float64{5, 1e19}}, {Size: 12.5}}}
	Clamp(&value)
	if first := value.Parts[0]; first.Size != most || *first.Used != -most || first.Limit != [2]float64{5, most} || value.Parts[1].Size != 12.5 {
		t.Errorf("limited to %+v, used %g", value, used)
	}
	if Sane(math.Inf(1)) || Sane(math.NaN()) || !Sane(-4) {
		t.Error("the range is wrong")
	}
}
