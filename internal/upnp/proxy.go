package upnp

import (
	"bytes"
	"context"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"

	"github.com/koron/go-ssdp"
)

type clientHostKey struct{}

// originBases lists the URL prefixes ("http://host:port") the device may use
// for itself in its replies. Devices usually write their IP address, even if
// they were addressed by name.
func originBases(target *url.URL) []string {
	port := target.Port()
	if port == "" {
		port = "80"
	}
	hosts := []string{target.Hostname()}
	if ips, err := net.LookupHost(target.Hostname()); err == nil {
		for _, ip := range ips {
			if ip != hosts[0] {
				hosts = append(hosts, ip)
			}
		}
	}
	bases := make([]string, 0, len(hosts))
	for _, h := range hosts {
		bases = append(bases, "http://"+net.JoinHostPort(h, port))
	}
	if port == "80" {
		// Must come after the forms with a port, which they are a prefix of.
		for _, h := range hosts {
			bases = append(bases, "http://"+h)
		}
	}
	return bases
}

// replaceBase replaces base with repl where base is not merely the beginning
// of a longer host name, address or port number.
func replaceBase(body, base, repl []byte) []byte {
	var out []byte
	for {
		i := bytes.Index(body, base)
		if i < 0 {
			return append(out, body...)
		}
		end := i + len(base)
		out = append(out, body[:i]...)
		if end < len(body) && isHostByte(body[end]) {
			out = append(out, base...)
		} else {
			out = append(out, repl...)
		}
		body = body[end:]
	}
}

func isHostByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c == '.' || c == '-' || c == ':'
}

func isXML(contentType string) bool {
	t, _, err := mime.ParseMediaType(contentType)
	return err == nil && (t == "text/xml" || t == "application/xml")
}

// NewProxy returns a handler that forwards requests to the device at target.
// The device's own address in XML replies is replaced by the address the
// client connected to; anything else, like media, is streamed unmodified.
// Requests are logged to accessLog unless it is nil.
func NewProxy(target *url.URL, errorLog, accessLog *log.Logger) http.Handler {
	bases := originBases(target)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DisableCompression = true

	proxy := &httputil.ReverseProxy{
		Transport: transport,
		ErrorLog:  errorLog,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: target.Scheme, Host: target.Host})
			r.Out.Header.Del("Accept-Encoding") // replies must stay rewritable
		},
		ModifyResponse: func(resp *http.Response) error {
			req := resp.Request
			if req.Method == http.MethodHead || !isXML(resp.Header.Get("Content-Type")) {
				return nil
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				return err
			}
			self := []byte("http://" + req.Context().Value(clientHostKey{}).(string))
			for _, base := range bases {
				body = replaceBase(body, []byte(base), self)
			}
			resp.Body = io.NopCloser(bytes.NewReader(body))
			resp.ContentLength = int64(len(body))
			resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
			return nil
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if accessLog != nil {
			accessLog.Printf("proxy: %s %s %s\n", r.RemoteAddr, r.Method, r.URL.Path)
		}
		// Use the socket's address, not the Host header, which is untrusted
		// and may be missing.
		host := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientHostKey{}, host)))
	})
}

// ProxyLocation provides the description URL of a proxy listening on addr.
// If addr has no specific IP, the URL uses this host's address in the network
// the SSDP message goes to, so it stays right when the address changes.
func ProxyLocation(target *url.URL, addr *net.TCPAddr) ssdp.LocationProvider {
	return ssdp.LocationProviderFunc(func(from net.Addr, ifi *net.Interface) string {
		ip := addr.IP
		if ip == nil || ip.IsUnspecified() {
			if ifi != nil {
				ip = interfaceIPv4(ifi)
			} else {
				ip = localIPFor(from)
			}
		}
		if ip == nil {
			return ""
		}
		location := *target
		location.Host = net.JoinHostPort(ip.String(), strconv.Itoa(addr.Port))
		return location.String()
	})
}

func interfaceIPv4(ifi *net.Interface) net.IP {
	addrs, err := ifi.Addrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.IP
		}
	}
	return nil
}

// localIPFor returns the source address used to reach remote. No packet is sent.
func localIPFor(remote net.Addr) net.IP {
	conn, err := net.Dial("udp4", remote.String())
	if err != nil {
		return nil
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP
}
