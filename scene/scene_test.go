package scene_test

import (
	"math"
	"slices"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestMeasure(t *testing.T) {
	o := scene.Options{FontSize: 20}
	for _, tc := range []struct {
		text string
		want float64
	}{
		{"", 0},
		{"iW", 23.32},
		{"猫🙂\u200d", 40},
		{"e\u0301", 11.12},
		{"A\r\n猫🙂<BR />短\\ni", 40},
		{"#65;&Omega;", 24.94},
	} {
		if got := o.Measure(tc.text); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Measure(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}

	var measured []string
	o = scene.Options{FontSize: math.Inf(1), Measurer: func(line string, size float64) float64 {
		if size != 16 {
			t.Errorf("measurer fontsize = %v, want 16", size)
		}
		measured = append(measured, line)
		if line == "甲" {
			return math.NaN()
		}
		return size / 2
	}}
	if got := o.Measure("甲<br>&amp;"); got != 16 || !slices.Equal(measured, []string{"甲", "&"}) {
		t.Errorf("custom measurement = %v, lines = %q", got, measured)
	}
}

func TestSafeHref(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{" HTTPS://example.test/路径?file=A%26B&amp;n=2 ", "HTTPS://example.test/路径?file=A%26B&n=2"},
		{"https://example.test/?discount=%25", "https://example.test/?discount=%25"},
		{"mailto:a@example.test", "mailto:a@example.test"},
		{"tel:+15550100", "tel:+15550100"},
		{"./read me#intro", "./read me#intro"},
		{"#intro", "#intro"},
		{"other?url=https://example.test", "other?url=https://example.test"},
		{"", ""},
		{"javascript:example", ""},
		{"data:text/html,example", ""},
		{"FILE:///tmp/example", ""},
		{"ftp://example.test", ""},
		{"java\tscript:example", ""},
		{"java&NewLine;script:example", ""},
		{"#106;avascript&colon;example", ""},
		{"jav&#x61;script:example", ""},
		{"javascript%253Aexample", ""},
		{"java%26%23x09%3bscript%3aexample", ""},
		{"https:///example.test", ""},
		{"//example.test", ""},
		{"%2f%2fexample.test", ""},
		{`/\example.test`, ""},
		{"\xffhttps://example.test", ""},
	} {
		if got := scene.SafeHref(tc.input); got != tc.want {
			t.Errorf("SafeHref(%q) = %q, want %q", tc.input, got, tc.want)
		} else if scene.SafeHref(got) != got {
			t.Errorf("SafeHref(%q) did not preserve its own result %q", tc.input, got)
		}
	}
}
