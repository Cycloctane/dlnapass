package upnp

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestReplaceBase(t *testing.T) {
	const base, repl = "http://10.0.0.1", "http://lan:1"
	for in, want := range map[string]string{
		"<a>http://10.0.0.1/x</a>http://10.0.0.1": "<a>http://lan:1/x</a>http://lan:1",
		"http://10.0.0.12/x http://10.0.0.1:81/x": "http://10.0.0.12/x http://10.0.0.1:81/x",
		"no address": "no address",
	} {
		if got := string(replaceBase([]byte(in), []byte(base), []byte(repl))); got != want {
			t.Errorf("replaceBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProxy(t *testing.T) {
	const media = "0123456789"
	var origin *httptest.Server
	origin = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != origin.Listener.Addr().String() {
			t.Errorf("origin got Host %q", r.Host)
		}
		if r.URL.Path == "/media" {
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(media))
			return
		}
		w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
		fmt.Fprintf(w, "<res>%s/media</res>", origin.URL)
	}))
	defer origin.Close()

	target, _ := url.Parse(origin.URL + "/rootDesc.xml")
	proxy := httptest.NewServer(NewProxy(target, log.New(io.Discard, "", 0), nil))
	defer proxy.Close()

	resp, err := http.Get(proxy.URL + "/browse")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if want := "<res>" + proxy.URL + "/media</res>"; string(body) != want {
		t.Errorf("got %q, want %q", body, want)
	}
	if resp.ContentLength != int64(len(body)) {
		t.Errorf("Content-Length %d, body has %d bytes", resp.ContentLength, len(body))
	}

	req, _ := http.NewRequest("GET", proxy.URL+"/media", nil)
	req.Header.Set("Range", "bytes=2-4")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "234" {
		t.Errorf("range request: got %d %q", resp.StatusCode, body)
	}
}

func TestProxyLocation(t *testing.T) {
	target, _ := url.Parse("http://10.0.0.1:8200/rootDesc.xml")
	from := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1900}
	for _, c := range []struct {
		addr *net.TCPAddr
		want string
	}{
		{&net.TCPAddr{IP: net.IPv6unspecified, Port: 8201}, "http://127.0.0.1:8201/rootDesc.xml"},
		{&net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: 8201}, "http://192.168.1.5:8201/rootDesc.xml"},
	} {
		if got := ProxyLocation(target, c.addr).Location(from, nil); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
}
