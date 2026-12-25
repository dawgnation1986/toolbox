package update

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.0", "1.1.0", 1},
		{"1.1.0", "v1.1.0", 0},
		{"1.1.0", "1.2.0", -1},
		{"v1.10.0", "1.9.9", 1},
		{"1.2.0-beta", "1.2.0", 0},
		{"V2.0", "1.99.99", 1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName("v1.2.0", "amd64"); got != "toolbox_1.2.0_linux_amd64.tar.gz" {
		t.Errorf("AssetName = %q", got)
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"v1.2.3": "1.2.3", "V1.2.3-rc1": "1.2.3", " 1.2.3+meta": "1.2.3"} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q, want %q", in, got, want)
		}
	}
}
