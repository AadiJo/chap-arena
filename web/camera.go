// The camera page: the team page's server passes everything under /cam/ on to the overhead camera's own server (Chap
// Cam, a separate program, usually on its own computer on the admin network), so a driver station opens it at
// http://10.0.100.5/cam/. The field switch only lets team networks reach port 80 here, so this is the camera's one way
// onto them, and nothing on the switch changes. Chap Cam's page asks for everything relative to where it's served, so
// it doesn't know about the prefix. The admin page's server passes /cam/ on the same way, so its camera chip opens the
// camera from wherever the admin page is open.
//
// The camera's address comes from settings on every request, so changing it needs no restart. Everything Chap Cam
// offers is passed on, to any computer that can open the team page: it has no logins of its own, so a team that can
// watch can also record, delete and calibrate.

package web

import (
	"fmt"
	"github.com/Team254/cheesy-arena/field"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

const cameraPrefix = "/cam"

// Gives up on a camera that's switched off in seconds instead of the system's minute or more. Nothing limits how long
// an answer takes after that: stopping a long recording takes a while, and the live picture never ends.
var cameraTransport = &http.Transport{
	DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
	MaxIdleConnsPerHost: 8,
	IdleConnTimeout:     90 * time.Second,
	// Chap Cam compresses what's worth compressing; pass its bytes on as they are.
	DisableCompression: true,
}

// Builds the handler both pages mount at cameraPrefix+"/". It passes the request on to the camera's server with the
// prefix removed, and responds 404 when no camera is set up and 502 when the camera doesn't answer.
func newCameraHandler(field *field.Field) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { serveCamera(field.CameraHost(), w, r) }
}

func serveCamera(host string, w http.ResponseWriter, r *http.Request) {
	if host == "" {
		writeCameraError(w, r, http.StatusNotFound, "No camera is set up", "Its address goes in Settings on the field computer.")
		return
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(&url.URL{Scheme: "http", Host: host})
			request.SetXForwarded()
		},
		// The live picture and the event feeds are endless responses, which ReverseProxy passes on as they're written.
		Transport: cameraTransport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// The browser closing a stream ends up here too, with nobody left to answer.
			if r.Context().Err() != nil {
				return
			}
			writeCameraError(
				w, r, http.StatusBadGateway, "The camera isn't answering",
				fmt.Sprintf("Nothing answered at %s. Check that Chap Cam is running and plugged into the field network.", host),
			)
		},
	}
	http.StripPrefix(cameraPrefix, proxy).ServeHTTP(w, r)
}

// Answers a browser opening the page with a page it can read, and Chap Cam's own requests with the API's error JSON.
func writeCameraError(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		writeError(w, status, fmt.Errorf("%s. %s", title, detail))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, cameraErrorPage, html.EscapeString(title), html.EscapeString(title), html.EscapeString(detail))
}

// In the team page's colors, with the way back to it.
const cameraErrorPage = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<link rel="icon" href="/favicon.png">
<style>
  body { margin: 0; min-height: 100vh; display: grid; place-content: center; gap: 6px; padding: 28px; background: #000; color: #fff; font: 14px/1.4 "SF Pro Text", -apple-system, "Segoe UI Variable Text", "Segoe UI", Roboto, system-ui, sans-serif; color-scheme: dark; }
  h1 { margin: 0; font-size: 15px; font-weight: 600; letter-spacing: -.01em; }
  p { margin: 0; color: #a3a3a3; max-width: 46ch; }
  a { color: #fff; }
</style>
</head>
<body>
<h1>%s</h1>
<p>%s</p>
<p><a href="/">Back to the field page</a></p>
</body>
</html>
`
