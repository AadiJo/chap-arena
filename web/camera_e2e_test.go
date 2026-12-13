// End-to-end test of the camera page: the real team and admin handlers, field controller and database, with a fake
// Chap Cam standing in for the overhead camera's server and real HTTP connections on both sides, so streams are
// streamed. The camera's address is set the way the operator sets it, over the admin API. Writes a transcript of every
// request and what the camera saw to e2e-output/camera-page.txt.
//
// Ways this can fail, each checked below:
//  1. Before a camera is set up, /cam/ reaches something, the page links to a camera, or a browser gets JSON where it
//     should get a page it can read.
//  2. An address that isn't a host or host:port is saved, or a new address only takes effect after a restart.
//  3. The page doesn't say there's a camera, on a station's network or off one.
//  4. The camera sees the /cam prefix, loses the query or the body, or gets a request meant for the team page.
//  5. A compressed response is unpacked or repacked on the way through.
//  6. Part of a video (a Range request) comes back whole, or as the wrong part.
//  7. An endless response (the event feed, the live picture) is held back instead of arriving as it's written.
//  8. The browser closing a stream leaves the camera sending it, so it goes on encoding a picture nobody watches.
//  9. A camera that's switched off hangs the page, or answers a browser with something it can't read.
// 10. Clearing the address leaves the camera reachable.
// 11. The admin page shows a camera before an address is saved, or goes on showing one after it's cleared.
// 12. The admin page's camera status doesn't follow the camera: it never turns ACTIVE once the camera answers, stays
//     ACTIVE after the camera is switched off, or keeps the last camera's answer for a new address.
// 13. Something else answering at the address, a web server that isn't Chap Cam, counts as the camera.
// 14. /cam/ on the admin page doesn't reach the camera, or the admin page's own API is passed on to it.

package web

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"github.com/Team254/cheesy-arena/field"
	"github.com/Team254/cheesy-arena/model"
	"github.com/Team254/cheesy-arena/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fake Chap Cam: a page, a compressed JSON status, a video that can be read in parts, an echo for writes, and an event
// feed that sends one event, waits to be told to send the second, and notes when its reader goes away. requests holds
// what browsers asked for. The app's own checks of whether the camera answers are left out of it: they come without
// X-Forwarded-For, which every passed-on request has.
type fakeCamera struct {
	mutex    sync.Mutex
	requests []string
	video    []byte
	// The feed sends on feedOpen once the first event is written and on feedClosed when the reader is gone. Sending on
	// nextEvent makes it write the second event.
	feedOpen, feedClosed, nextEvent chan struct{}
}

func (camera *fakeCamera) seen() []string {
	camera.mutex.Lock()
	defer camera.mutex.Unlock()
	return append([]string{}, camera.requests...)
}

func (camera *fakeCamera) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.Header.Get("X-Forwarded-For") != "" {
		camera.mutex.Lock()
		camera.requests = append(
			camera.requests, strings.TrimSpace(fmt.Sprintf("%s %s %s", r.Method, r.URL.RequestURI(), body)),
		)
		camera.mutex.Unlock()
	}
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Chap Cam</title><script type="module" src="./assets/app.js"></script>`)
	case "/assets/app.js":
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, `fetch("api/status")`)
	case "/api/status":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		packed := gzip.NewWriter(w)
		fmt.Fprint(packed, `{"camera":"connected"}`)
		packed.Close()
	case "/api/recordings":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"got": string(body), "for": r.Header.Get("X-Forwarded-For")})
	case "/api/recordings/take1/video":
		http.ServeContent(w, r, "video.mp4", time.Time{}, bytes.NewReader(camera.video))
	case "/api/events":
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: status\ndata: 1\n\n")
		w.(http.Flusher).Flush()
		camera.feedOpen <- struct{}{}
		select {
		case <-camera.nextEvent:
			fmt.Fprint(w, "event: status\ndata: 2\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case <-r.Context().Done():
		}
		camera.feedClosed <- struct{}{}
	default:
		http.NotFound(w, r)
	}
}

func TestCameraPageEndToEnd(t *testing.T) {
	var transcript strings.Builder
	note := func(format string, args ...any) { fmt.Fprintf(&transcript, format+"\n", args...) }
	t.Cleanup(
		func() {
			outputDir := filepath.Join("..", "e2e-output")
			_ = os.MkdirAll(outputDir, 0755)
			_ = os.WriteFile(filepath.Join(outputDir, "camera-page.txt"), []byte(transcript.String()), 0644)
		},
	)

	ap := &fakeAccessPoint{}
	apServer := httptest.NewServer(ap)
	defer apServer.Close()
	camera := &fakeCamera{
		video:    bytes.Repeat([]byte("0123456789"), 100),
		feedOpen: make(chan struct{}, 1), feedClosed: make(chan struct{}, 1), nextEvent: make(chan struct{}),
	}
	cameraServer := httptest.NewServer(camera)
	defer cameraServer.Close()
	cameraAddress := strings.TrimPrefix(cameraServer.URL, "http://")

	database, err := model.OpenDatabase(filepath.Join(t.TempDir(), "event.db"))
	require.Nil(t, err)
	defer database.Close()
	recordingsDir := t.TempDir()
	fieldController, err := field.New(
		database, field.Options{DriverStationPorts: field.DefaultDriverStationPorts, RecordingsDir: recordingsDir},
	)
	require.Nil(t, err)
	go fieldController.Run()
	admin := httptest.NewServer(
		NewWeb(fieldController, NewLogTail(200), update.New(update.Options{Current: "dev"})).newHandler(),
	)
	defer admin.Close()
	// Built before any camera is set up, like the one main starts.
	teamHandler := NewTeamHandler(fieldController, recordingsDir)
	team := httptest.NewServer(teamHandler)
	defer team.Close()

	// A browser on the field network. It doesn't follow redirects or unpack responses, so the test sees what was sent.
	browser := &http.Client{
		Transport:     &http.Transport{DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
	defer browser.CloseIdleConnections()
	type answer struct {
		status int
		header http.Header
		body   string
	}
	// A request to the team page's server, or the admin page's. accept is what the browser says it wants: a page it's
	// opening, or anything for a request the page makes.
	ask := func(server *httptest.Server, method, path, accept string, header map[string]string, body string) answer {
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		require.Nil(t, err)
		request.Header.Set("Accept", accept)
		for name, value := range header {
			request.Header.Set(name, value)
		}
		response, err := browser.Do(request)
		require.Nil(t, err, path)
		defer response.Body.Close()
		responseBody, _ := io.ReadAll(response.Body)
		shown := string(responseBody)
		if response.Header.Get("Content-Encoding") != "" {
			shown = fmt.Sprintf("(%d bytes, %s)", len(responseBody), response.Header.Get("Content-Encoding"))
		}
		on := ""
		if server == admin {
			on = "admin page "
		}
		note("== %s%s %s %s\n-> %d %s", on, method, path, body, response.StatusCode, shown)
		return answer{response.StatusCode, response.Header, string(responseBody)}
	}
	get := func(method, path, accept string, header map[string]string, body string) answer {
		return ask(team, method, path, accept, header, body)
	}
	const page, anything = "text/html,application/xhtml+xml,*/*;q=0.8", "*/*"
	// The station view for the computer at address, which the switch's routing decides, so it's set on the request.
	stationFrom := func(address string) stationView {
		request := httptest.NewRequest("GET", "/api/station", http.NoBody)
		request.RemoteAddr = address + ":51234"
		recorder := httptest.NewRecorder()
		teamHandler.ServeHTTP(recorder, request)
		note("== GET /api/station from %s\n-> %d %s", address, recorder.Code, recorder.Body)
		require.Equal(t, http.StatusOK, recorder.Code, address)
		var view stationView
		require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &view))
		return view
	}
	adminCall := func(method, path string, body any) (int, string) {
		b, _ := json.Marshal(body)
		request, _ := http.NewRequest(method, admin.URL+path, bytes.NewReader(b))
		response, err := http.DefaultClient.Do(request)
		require.Nil(t, err)
		defer response.Body.Close()
		responseBody, _ := io.ReadAll(response.Body)
		note("== admin %s %s %s\n-> %d %s", method, path, b, response.StatusCode, responseBody)
		return response.StatusCode, string(responseBody)
	}
	settings := func() model.EventSettings {
		status, body := adminCall("GET", "/api/settings", nil)
		require.Equal(t, http.StatusOK, status)
		var settings model.EventSettings
		require.Nil(t, json.Unmarshal([]byte(body), &settings))
		return settings
	}
	setCamera := func(address string) (int, string) {
		changed := settings()
		changed.CameraAddress = address
		return adminCall("PUT", "/api/settings", changed)
	}
	// What the admin page's camera chip shows: "" for no chip, or UNKNOWN, ACTIVE or ERROR. Read without a note, since
	// the page asks every second.
	cameraStatus := func() string {
		response, err := http.Get(admin.URL + "/api/status")
		require.Nil(t, err)
		defer response.Body.Close()
		var status field.Status
		require.Nil(t, json.NewDecoder(response.Body).Decode(&status))
		return status.CameraStatus
	}
	// Waits for the chip to show want, as the page's polling would see it.
	cameraStatusBecomes := func(want, when string) {
		got := ""
		assert.Eventually(
			t, func() bool { got = cameraStatus(); return got == want }, 6*time.Second, 20*time.Millisecond, when,
		)
		note("== admin page's camera status %s\n-> %q", when, got)
	}

	// The operator points the app at the AP and puts team 254 on R1, so there's a station's network to ask from.
	initial := settings()
	initial.ApAddress = strings.TrimPrefix(apServer.URL, "http://")
	status, _ := adminCall("PUT", "/api/settings", initial)
	require.Equal(t, http.StatusOK, status)
	status, _ = adminCall("PUT", "/api/stations", [6]field.Assignment{{TeamId: 254, WpaKey: "poofs254key"}})
	require.Equal(t, http.StatusOK, status)
	const onStation, onAdminNetwork = "10.2.54.20", "10.0.100.9"
	require.Equal(t, "R1", stationFrom(onStation).Station)

	// 1. No camera yet: nothing to reach, nothing to link to.
	opened := get("GET", "/cam/", page, nil, "")
	assert.Equal(t, http.StatusNotFound, opened.status)
	assert.Contains(t, opened.header.Get("Content-Type"), "text/html")
	assert.Contains(t, opened.body, "No camera is set up")
	asked := get("GET", "/cam/api/status", anything, nil, "")
	assert.Equal(t, http.StatusNotFound, asked.status)
	assert.Contains(t, asked.header.Get("Content-Type"), "application/json")
	assert.Contains(t, asked.body, `"error":"No camera is set up`)
	assert.False(t, stationFrom(onStation).Camera)
	assert.False(t, stationFrom(onAdminNetwork).Camera)
	// 11. Nor a chip on the admin page, and nothing behind its /cam/.
	assert.Equal(t, "", cameraStatus())
	assert.Equal(t, http.StatusNotFound, ask(admin, "GET", "/cam/", page, nil, "").status)
	assert.Empty(t, camera.seen())

	// 2. What isn't an address is turned away and nothing changes.
	for _, address := range []string{"http://" + cameraAddress, cameraAddress + "/", "10.0.100.20:99999", "10.0.100.20:"} {
		status, body := setCamera(address)
		assert.Equal(t, http.StatusBadRequest, status, address)
		assert.Contains(t, body, "camera address must be a host or host:port", address)
	}
	assert.Equal(t, "", settings().CameraAddress)
	assert.False(t, stationFrom(onStation).Camera)

	// 2 and 3. The address works as soon as it's saved, spaces from a paste and all, and the page says so everywhere.
	status, _ = setCamera("  " + cameraAddress + " ")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, cameraAddress, settings().CameraAddress)
	on := stationFrom(onStation)
	assert.True(t, on.Camera)
	assert.Equal(t, "R1", on.Station)
	assert.Equal(t, 254, on.TeamId)
	off := stationFrom(onAdminNetwork)
	assert.True(t, off.Camera)
	assert.Equal(t, "", off.Station)
	// 12. The admin page's chip turns up, and says the camera answers.
	assert.NotEqual(t, "", cameraStatus())
	cameraStatusBecomes("ACTIVE", "with the camera running")

	// 4. The camera sees its own paths. /cam alone goes to /cam/, so the page's relative addresses land under it.
	bare := get("GET", "/cam", page, nil, "")
	assert.Equal(t, http.StatusTemporaryRedirect, bare.status)
	assert.Equal(t, "/cam/", bare.header.Get("Location"))
	opened = get("GET", "/cam/", page, nil, "")
	assert.Equal(t, http.StatusOK, opened.status)
	assert.Contains(t, opened.body, "<title>Chap Cam</title>")
	script := get("GET", "/cam/assets/app.js", anything, nil, "")
	assert.Equal(t, http.StatusOK, script.status)
	assert.Equal(t, "text/javascript", script.header.Get("Content-Type"))
	listed := get("GET", "/cam/api/recordings?sort=newest&tag=auto%20left", anything, nil, "")
	assert.Equal(t, http.StatusOK, listed.status)
	started := get(
		"POST", "/cam/api/recordings", anything, map[string]string{"Content-Type": "application/json"}, `{"title":"auto"}`,
	)
	assert.Equal(t, http.StatusOK, started.status)
	assert.Contains(t, started.body, `"got":"{\"title\":\"auto\"}"`)
	assert.Contains(t, started.body, `"for":"127.0.0.1"`)
	missing := get("DELETE", "/cam/api/recordings/nothing", anything, nil, "")
	assert.Equal(t, http.StatusNotFound, missing.status)
	// The team page's own routes stay its own.
	home := get("GET", "/", page, nil, "")
	assert.Contains(t, home.body, `<a id="camera" href="/cam/" hidden>`)
	get("GET", "/api/recordings", anything, nil, "")
	assert.Equal(
		t,
		[]string{
			"GET /", "GET /assets/app.js", "GET /api/recordings?sort=newest&tag=auto%20left",
			`POST /api/recordings {"title":"auto"}`, "DELETE /api/recordings/nothing",
		},
		camera.seen(),
	)

	// 5. A compressed response arrives as the camera packed it.
	packed := get("GET", "/cam/api/status", anything, map[string]string{"Accept-Encoding": "gzip"}, "")
	assert.Equal(t, http.StatusOK, packed.status)
	assert.Equal(t, "gzip", packed.header.Get("Content-Encoding"))
	unpacker, err := gzip.NewReader(strings.NewReader(packed.body))
	require.Nil(t, err)
	unpacked, err := io.ReadAll(unpacker)
	require.Nil(t, err)
	assert.Equal(t, `{"camera":"connected"}`, string(unpacked))

	// 6. Part of a video is that part.
	part := get("GET", "/cam/api/recordings/take1/video", anything, map[string]string{"Range": "bytes=105-124"}, "")
	assert.Equal(t, http.StatusPartialContent, part.status)
	assert.Equal(t, "bytes 105-124/1000", part.header.Get("Content-Range"))
	assert.Equal(t, "56789012345678901234", part.body)

	// 7. The feed's first event arrives while the camera is still holding the second.
	within := func(what string, signal <-chan struct{}) {
		select {
		case <-signal:
		case <-time.After(5 * time.Second):
			require.Fail(t, "timed out waiting for "+what)
		}
	}
	feedRequest, err := http.NewRequest("GET", team.URL+"/cam/api/events", http.NoBody)
	require.Nil(t, err)
	feed, err := (&http.Client{Transport: browser.Transport}).Do(feedRequest)
	require.Nil(t, err)
	assert.Equal(t, "text/event-stream", feed.Header.Get("Content-Type"))
	within("the camera to open the feed", camera.feedOpen)
	events := bufio.NewReader(feed.Body)
	nextEvent := func() string {
		event := make(chan string, 1)
		go func() {
			var lines []string
			for {
				line, err := events.ReadString('\n')
				if err != nil || line == "\n" {
					break
				}
				lines = append(lines, strings.TrimSpace(line))
			}
			event <- strings.Join(lines, " | ")
		}()
		select {
		case got := <-event:
			note("== event from /cam/api/events\n-> %s", got)
			return got
		case <-time.After(5 * time.Second):
			require.Fail(t, "an event the camera wrote didn't arrive")
			return ""
		}
	}
	assert.Equal(t, "event: status | data: 1", nextEvent())
	camera.nextEvent <- struct{}{}
	assert.Equal(t, "event: status | data: 2", nextEvent())

	// 8. Closing the feed reaches the camera.
	select {
	case <-camera.feedClosed:
		require.Fail(t, "the camera's feed ended while the browser was still reading it")
	default:
	}
	feed.Body.Close()
	within("the camera to see the feed close", camera.feedClosed)
	note("== feed closed by the browser\n-> the camera stopped sending")

	// 14. The admin page passes /cam/ on as well, and keeps its own API to itself.
	passed := len(camera.seen())
	bare = ask(admin, "GET", "/cam", page, nil, "")
	assert.Equal(t, http.StatusTemporaryRedirect, bare.status)
	assert.Equal(t, "/cam/", bare.header.Get("Location"))
	opened = ask(admin, "GET", "/cam/", page, nil, "")
	assert.Equal(t, http.StatusOK, opened.status)
	assert.Contains(t, opened.body, "<title>Chap Cam</title>")
	started = ask(
		admin, "POST", "/cam/api/recordings", anything, map[string]string{"Content-Type": "application/json"},
		`{"title":"teleop"}`,
	)
	assert.Equal(t, http.StatusOK, started.status)
	assert.Equal(t, http.StatusNotFound, ask(admin, "DELETE", "/cam/api/recordings/nothing", anything, nil, "").status)
	assert.Equal(t, "ACTIVE", cameraStatus())
	assert.Equal(
		t, []string{"GET /", `POST /api/recordings {"title":"teleop"}`, "DELETE /api/recordings/nothing"},
		camera.seen()[passed:],
	)
	// The chip is a link to it. Read without a note: the whole page would bury the transcript.
	adminPage, err := http.Get(admin.URL + "/")
	require.Nil(t, err)
	markup, _ := io.ReadAll(adminPage.Body)
	adminPage.Body.Close()
	assert.Contains(t, string(markup), `<a class="ind" id="camera" href="/cam/" target="_blank" hidden>`)

	// 13. A web server that isn't Chap Cam isn't the camera. Going back to the camera's address brings its answer back.
	notCamera := httptest.NewServer(http.NotFoundHandler())
	defer notCamera.Close()
	status, _ = setCamera(strings.TrimPrefix(notCamera.URL, "http://"))
	require.Equal(t, http.StatusOK, status)
	cameraStatusBecomes("ERROR", "with another web server at the address")
	status, _ = setCamera(cameraAddress)
	require.Equal(t, http.StatusOK, status)
	cameraStatusBecomes("ACTIVE", "back at the camera's address")

	// 9. A camera that's switched off gets a quick answer a person can read, and the page's requests an error.
	cameraServer.Close()
	began := time.Now()
	opened = get("GET", "/cam/", page, nil, "")
	assert.Equal(t, http.StatusBadGateway, opened.status)
	assert.Contains(t, opened.header.Get("Content-Type"), "text/html")
	assert.Contains(t, opened.body, "The camera isn&#39;t answering")
	assert.Contains(t, opened.body, cameraAddress)
	assert.Contains(t, opened.body, `<a href="/">`)
	asked = get("GET", "/cam/api/status", anything, nil, "")
	assert.Equal(t, http.StatusBadGateway, asked.status)
	assert.Contains(t, asked.body, `"error":"The camera isn't answering`)
	assert.Less(t, time.Since(began), 4*time.Second)
	assert.True(t, stationFrom(onStation).Camera)
	// 12. The chip stays, and says the camera doesn't answer.
	cameraStatusBecomes("ERROR", "with the camera switched off")

	// 10. Clearing the address takes the camera away again.
	status, _ = setCamera("")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, http.StatusNotFound, get("GET", "/cam/", page, nil, "").status)
	assert.False(t, stationFrom(onStation).Camera)
	assert.False(t, stationFrom(onAdminNetwork).Camera)
	// 11. The admin page's chip goes with it, at once.
	assert.Equal(t, "", cameraStatus())
	assert.Equal(t, http.StatusNotFound, ask(admin, "GET", "/cam/", page, nil, "").status)
}
