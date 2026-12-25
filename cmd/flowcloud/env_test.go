package main

import "testing"

func TestInstalledServices(t *testing.T) {
	for _, c := range []struct{ services, tikaURL, officeURL, tika, office string }{
		{"", "", "", "", ""}, // installation minimale
		{"onlyoffice,tika", "", "", "http://tika:9998", "http://onlyoffice"},
		{"tika", "off", "", "", ""}, // ancien réglage
		{"", "http://ailleurs:9998", "", "http://ailleurs:9998", ""},
	} {
		t.Setenv("FLOWCLOUD_SERVICES", c.services)
		t.Setenv("TIKA_URL", c.tikaURL)
		t.Setenv("ONLYOFFICE_INTERNAL_URL", c.officeURL)
		if _, tika, office := installedServices(); tika != c.tika || office != c.office {
			t.Errorf("%+v : tika %q, onlyoffice %q", c, tika, office)
		}
	}
}
