package field

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestCameraHost(t *testing.T) {
	hosts := []struct{ address, host string }{
		{"", ""},
		{"10.0.100.20", "10.0.100.20:8000"},
		{"10.0.100.20:8765", "10.0.100.20:8765"},
		{"chap-cam.local", "chap-cam.local:8000"},
		{"chap-cam.local:80", "chap-cam.local:80"},
		{"[fe80::1]", "[fe80::1]:8000"},
		{"[fe80::1]:8765", "[fe80::1]:8765"},
	}
	for _, test := range hosts {
		host, err := cameraHost(test.address)
		assert.Nil(t, err, test.address)
		assert.Equal(t, test.host, host, test.address)
	}

	// Anything a browser's address bar would take but a connection can't: a URL, a path, a login, a port that isn't one.
	for _, address := range []string{
		"http://10.0.100.20:8000", "10.0.100.20:8000/", "10.0.100.20/cam", "10.0.100.20:", "10.0.100.20:0",
		"10.0.100.20:65536", "10.0.100.20:http", "user@10.0.100.20", "10.0.100.20?x=1", "10.0.100.20#live", "10.0.100 .20",
		":8000", "fe80::1",
	} {
		host, err := cameraHost(address)
		assert.NotNil(t, err, address)
		assert.Equal(t, "", host, address)
	}
}
