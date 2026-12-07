// The overhead camera's server (Chap Cam) is a separate program, usually on its own computer on the field network.
// This app only knows its address, from model.EventSettings.CameraAddress, so the team page can pass requests on to it
// (see web/camera.go).

package field

import (
	"errors"
	"net"
	"net/url"
	"strconv"
)

// The port Chap Cam listens on unless it's started with another, used when the address in settings has none.
const DefaultCameraPort = "8000"

// Turns the camera address from settings into the host:port to connect to, adding the default port to a bare host.
// Returns "" for a blank address, and an error for anything that isn't a host or host:port, such as a URL.
func cameraHost(address string) (string, error) {
	if address == "" {
		return "", nil
	}
	invalid := errors.New("camera address must be a host or host:port, like 10.0.100.20:8000")
	parsed, err := url.Parse("http://" + address)
	if err != nil || parsed.Host != address || parsed.Hostname() == "" {
		return "", invalid
	}
	port := parsed.Port()
	if port == "" {
		if parsed.Host != parsed.Hostname() && parsed.Host != "["+parsed.Hostname()+"]" {
			return "", invalid // A trailing colon with no port.
		}
		port = DefaultCameraPort
	} else if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return "", invalid
	}
	return net.JoinHostPort(parsed.Hostname(), port), nil
}
