// The overhead camera's server (Chap Cam) is a separate program, usually on its own computer on the field network.
// This app only knows its address, from model.EventSettings.CameraAddress, so the team and admin pages can pass
// requests on to it (see web/camera.go), and asks it every couple of seconds whether it's there, for Status.

package field

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// The port Chap Cam listens on unless it's started with another, used when the address in settings has none.
const DefaultCameraPort = "8000"

// How often the camera's server is asked whether it's there.
const cameraCheckPeriod = 2 * time.Second

// A camera that hasn't answered by the time the next check would be due isn't answering.
var cameraClient = &http.Client{Timeout: cameraCheckPeriod}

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

// Asks whether Chap Cam is at host, by its status route. Nothing answering is an error, and so is another web server.
func checkCamera(host string) error {
	response, err := cameraClient.Get("http://" + host + "/api/status")
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s, so it isn't Chap Cam", host, response.Status)
	}
	return nil
}

// Keeps the camera's status current, forever: checks the camera every cameraCheckPeriod, and at once when its address
// changes (loadSettings says so on cameraChanged).
func (field *Field) monitorCamera() {
	for {
		if host := field.CameraHost(); host != "" {
			field.setCameraStatus(host, checkCamera(host))
		}
		select {
		case <-time.After(cameraCheckPeriod):
		case <-field.cameraChanged:
		}
	}
}

// Records what a check of the camera at host found, and logs it when it's news. A check that came back after the
// address changed is dropped: it's about another camera.
func (field *Field) setCameraStatus(host string, err error) {
	status := "ACTIVE"
	if err != nil {
		status = "ERROR"
	}
	field.mutex.Lock()
	defer field.mutex.Unlock()
	if current, _ := cameraHost(field.settings.CameraAddress); current != host || field.cameraStatus == status {
		return
	}
	field.cameraStatus = status
	if err != nil {
		log.Printf("Camera isn't answering: %v", err)
	} else {
		log.Printf("Camera is answering at %s.", host)
	}
}
