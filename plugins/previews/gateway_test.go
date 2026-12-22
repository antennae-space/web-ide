package previews

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"antennae.space/ide/lib/identity"
	"antennae.space/ide/plugins/previews/internal/preview"
	"antennae.space/ide/pod/plugins"
	"github.com/coder/websocket"
)

type previewLinkPod struct {
	plugins.Pod
}

func (previewLinkPod) Gateway() (string, string) { return "source", "gateway" }

func TestGatewayPreviewUsesProjectDial(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s", r.Host, r.URL.RequestURI())
	}))
	defer app.Close()

	pv := preview.New(nil, nil, nil)
	defer pv.Shutdown()
	var dialer net.Dialer
	st, err := pv.Start(preview.Spec{AppPort: 5173, SavedServe: true}, "console", func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "127.0.0.1:5173" {
			return nil, fmt.Errorf("unexpected app address: %s", addr)
		}
		return dialer.DialContext(ctx, network, app.Listener.Addr().String())
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := newGatewayLinks(previewLinkPod{}, pv)
	g.outgoing[st.ID] = "gateway"

	get := func(key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/app/"+st.ID+"/example?q=abc", nil)
		ctx := identity.WithPeer(req.Context(), &identity.Cert{Kind: identity.KindPod, Key: key})
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}
	if rec := get("another-pod"); rec.Code != http.StatusForbidden {
		t.Fatalf("other pod got HTTP %d", rec.Code)
	}
	if rec := get("gateway"); rec.Code != http.StatusOK || rec.Body.String() != "localhost:5173 /example?q=abc" {
		t.Fatalf("gateway got HTTP %d: %s", rec.Code, rec.Body)
	}
	pv.Close(st.ID)
	if rec := get("gateway"); rec.Code != http.StatusNotFound {
		t.Fatalf("closed preview returned HTTP %d", rec.Code)
	}
}

type gatewayListenerPod struct{ plugins.Pod }
type gatewayListenerPeers struct{ plugins.Peers }

func (gatewayListenerPod) Gateway() (string, string)      { return "gateway", "gateway" }
func (gatewayListenerPod) Peers() plugins.Peers           { return gatewayListenerPeers{} }
func (gatewayListenerPeers) Transport() http.RoundTripper { return http.DefaultTransport }

type retryGatewayPod struct {
	plugins.Pod
	peers plugins.Peers
}

func (p retryGatewayPod) Peers() plugins.Peers { return p.peers }

type retryGatewayPeers struct {
	plugins.Peers
	transport http.RoundTripper
}

func (p retryGatewayPeers) Transport() http.RoundTripper { return p.transport }

type failOnceTransport struct{ calls int }

func (t *failOnceTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.calls++
	if t.calls == 1 {
		return nil, fmt.Errorf("failed to WebSocket dial: expected handshake response status code 101 but got 404")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("54321"))}, nil
}

func TestGatewayRequestRetriesRelaySignal404(t *testing.T) {
	tr := &failOnceTransport{}
	g := newGatewayLinks(retryGatewayPod{peers: retryGatewayPeers{transport: tr}}, nil)
	port, err := g.request(context.Background(), "gateway", "0123456789abcdef0123456789abcdef", http.MethodPut, 5173)
	if err != nil {
		t.Fatal(err)
	}
	if port != 54321 || tr.calls != 2 {
		t.Fatalf("request returned port %d after %d calls", port, tr.calls)
	}
}

type deadlineTransport struct {
	deadlines map[string]time.Duration
}

func (t *deadlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	deadline, ok := req.Context().Deadline()
	if !ok {
		return nil, fmt.Errorf("request has no deadline")
	}
	t.deadlines[req.Method] = time.Until(deadline)
	if req.Method == http.MethodPut {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("54321"))}, nil
	}
	return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
}

func TestGatewayRequestAllowsColdTunnelSetup(t *testing.T) {
	tr := &deadlineTransport{deadlines: map[string]time.Duration{}}
	g := newGatewayLinks(retryGatewayPod{peers: retryGatewayPeers{transport: tr}}, nil)
	if _, err := g.request(context.Background(), "gateway", "0123456789abcdef0123456789abcdef", http.MethodPut, 5173); err != nil {
		t.Fatal(err)
	}
	if got := tr.deadlines[http.MethodPut]; got < linkOpenTimeout-time.Second {
		t.Fatalf("open deadline = %s, want at least %s", got, linkOpenTimeout-time.Second)
	}
	if _, err := g.request(context.Background(), "gateway", "0123456789abcdef0123456789abcdef", http.MethodPatch, 0); err != nil {
		t.Fatal(err)
	}
	if got := tr.deadlines[http.MethodPatch]; got > linkTimeout || got < linkTimeout-time.Second {
		t.Fatalf("renewal deadline = %s, want about %s", got, linkTimeout)
	}
}

type routedGatewayPod struct {
	plugins.Pod
	own, gateway string
	peers        plugins.Peers
}

func (p routedGatewayPod) Gateway() (string, string)   { return p.own, p.gateway }
func (p routedGatewayPod) Peers() plugins.Peers        { return p.peers }
func (routedGatewayPod) Authorized(*http.Request) bool { return true }

type routedGatewayPeers struct {
	plugins.Peers
	transport http.RoundTripper
}

func (p routedGatewayPeers) Transport() http.RoundTripper { return p.transport }

type routedGatewayTransport struct {
	peers map[string]string
}

func (t routedGatewayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	target, ok := t.peers[req.URL.Host]
	if !ok {
		return nil, fmt.Errorf("unknown peer %q", req.URL.Host)
	}
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host = u.Scheme, u.Host
	out.Host = u.Host
	return http.DefaultTransport.RoundTrip(out)
}

func peerHandler(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(identity.WithPeer(r.Context(), &identity.Cert{Kind: identity.KindPod, Key: key}))
		http.StripPrefix("/_peer/previews", next).ServeHTTP(w, r)
	})
}

func availablePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestGatewayPreviewPrefersPortAndFallsBackWhenTaken(t *testing.T) {
	g := newGatewayLinks(gatewayListenerPod{}, nil)
	defer g.stop()
	key := linkKey{"source", "0123456789abcdef0123456789abcdef"}

	wanted := availablePort(t)
	link, err := g.listen(key, wanted)
	if err != nil {
		t.Fatal(err)
	}
	if link.port != wanted {
		t.Fatalf("preferred port = %d, want %d", link.port, wanted)
	}
	g.remove(key)

	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	wanted = busy.Addr().(*net.TCPAddr).Port
	link, err = g.listen(key, wanted)
	if err != nil {
		t.Fatal(err)
	}
	if link.port == wanted {
		t.Fatalf("gateway reused occupied port %d", wanted)
	}
}

func TestGatewayPreviewRelaysWebSocket(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		ctx := r.Context()
		for {
			kind, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if err := c.Write(ctx, kind, data); err != nil {
				return
			}
		}
	}))
	defer app.Close()

	port := availablePort(t)
	var dialer net.Dialer
	pv := preview.New(nil, nil, nil)
	defer pv.Shutdown()
	st, err := pv.Start(preview.Spec{AppPort: port, SavedServe: true}, "console", func(ctx context.Context, network, addr string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, app.Listener.Addr().String())
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var sourceLinks, gatewayLinks *gatewayLinks
	var sourceServer, gatewayServer *httptest.Server
	sourceServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peerHandler("gateway", sourceLinks).ServeHTTP(w, r)
	}))
	defer sourceServer.Close()
	gatewayServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peerHandler("source", gatewayLinks).ServeHTTP(w, r)
	}))
	defer gatewayServer.Close()

	sourceURL, gatewayURL := sourceServer.URL, gatewayServer.URL
	sourcePeers := routedGatewayPeers{transport: routedGatewayTransport{peers: map[string]string{"gateway": gatewayURL}}}
	gatewayPeers := routedGatewayPeers{transport: routedGatewayTransport{peers: map[string]string{"source": sourceURL}}}
	sourcePod := routedGatewayPod{own: "source", gateway: "gateway", peers: sourcePeers}
	gatewayPod := routedGatewayPod{own: "gateway", gateway: "gateway", peers: gatewayPeers}
	sourceLinks = newGatewayLinks(sourcePod, pv)
	gatewayLinks = newGatewayLinks(gatewayPod, nil)
	defer sourceLinks.stop()
	defer gatewayLinks.stop()
	// Each wrapper mirrors the core pod router, which strips the plugin route before dispatch.

	opened, err := sourceLinks.open(context.Background(), st, "gateway")
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.GatewayURL; got != "http://127.0.0.1:"+strconv.Itoa(port)+"/" {
		t.Fatalf("Gateway URL = %q, want preferred port %d", got, port)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://127.0.0.1:"+strconv.Itoa(port)+"/socket", nil)
	if err != nil {
		t.Fatalf("Gateway WebSocket dial: %v", err)
	}
	defer c.Close(websocket.StatusNormalClosure, "")
	if err := c.Write(ctx, websocket.MessageText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, got, err := c.Read(ctx)
	if err != nil || string(got) != "hello" {
		t.Fatalf("Gateway WebSocket echo = %q, %v", got, err)
	}
}

func TestGatewayPreviewLeaseExpires(t *testing.T) {
	g := newGatewayLinks(gatewayListenerPod{}, nil)
	defer g.stop()
	key := linkKey{"source", "preview"}
	control := func(method string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		g.control(rec, httptest.NewRequest(method, "/", nil), key)
		return rec
	}
	if rec := control(http.MethodPut); rec.Code != http.StatusOK {
		t.Fatalf("opening returned HTTP %d", rec.Code)
	}
	if rec := control(http.MethodPatch); rec.Code != http.StatusNoContent {
		t.Fatalf("renewing returned HTTP %d", rec.Code)
	}

	g.mu.Lock()
	link := g.incoming[key]
	link.deadline = time.Now()
	link.timer.Reset(0)
	g.mu.Unlock()

	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		g.mu.Lock()
		expired := g.incoming[key] == nil
		g.mu.Unlock()
		if expired {
			if rec := control(http.MethodPatch); rec.Code != http.StatusNotFound {
				t.Fatalf("renewal recreated an expired link: HTTP %d", rec.Code)
			}
			conn, err := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", link.port))
			if err == nil {
				_ = conn.Close()
				t.Fatal("the expired listener still accepts connections")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the link did not expire")
}
