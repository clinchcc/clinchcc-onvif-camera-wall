package main

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAddress(t *testing.T) {
	for input, want := range map[string]string{"camera:2020": "http://camera:2020/onvif/device_service", "https://camera/device": "https://camera/device", "rtsp://camera:554/stream2": "rtsp://camera:554/stream2", "[fd00::123]:2020": "http://[fd00::123]:2020/onvif/device_service"} {
		u, e := parseAddress(input)
		if e != nil || u.String() != want {
			t.Errorf("%q got %v %v", input, u, e)
		}
	}
	for _, bad := range []string{"file:///private", "http://user:secret@camera", "rtsp://camera/stream#secret", ""} {
		if _, e := parseAddress(bad); e == nil {
			t.Errorf("allowed %q", bad)
		}
	}
}
func TestDigest(t *testing.T) {
	u, _ := parseAddress("http://camera/path")
	a, e := digestAuth(`Digest realm="lab", nonce="test", qop="auth", algorithm=MD5`, u, "user", "password")
	if e != nil {
		t.Fatal(e)
	}
	kv := map[string]string{}
	for _, v := range authKV.FindAllStringSubmatch(a, -1) {
		x := v[2]
		if x == "" {
			x = v[3]
		}
		kv[v[1]] = x
	}
	h := func(s string) string { return fmt.Sprintf("%x", md5.Sum([]byte(s))) }
	want := h(h("user:lab:password") + ":test:00000001:" + kv["cnonce"] + ":auth:" + h("POST:/path"))
	if kv["response"] != want || strings.Contains(a, "password") {
		t.Fatalf("incorrect Digest")
	}
}
func TestStreamsFromFixture(t *testing.T) {
	for _, kind := range []string{"standard", "digest", "fallback", "soap11"} {
		t.Run(kind, func(t *testing.T) {
			var v *httptest.Server
			var queried atomic.Int32
			v = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if kind == "digest" && r.Header.Get("Authorization") == "" {
					w.Header().Set("WWW-Authenticate", `Digest realm="lab", nonce="test", qop="auth", algorithm=MD5`)
					w.WriteHeader(401)
					return
				}
				if kind == "soap11" && strings.HasPrefix(r.Header.Get("Content-Type"), "application/soap+xml") {
					w.WriteHeader(415)
					return
				}
				d := make([]byte, 65536)
				n, _ := r.Body.Read(d)
				p := string(d[:n])
				if !strings.Contains(p, "PasswordDigest") || strings.Contains(p, "unshown-secret") {
					t.Errorf("missing WSSE or secret leaked")
				}
				xml := `<Envelope><Body>%s</Body></Envelope>`
				switch {
				case strings.Contains(p, "GetServices"):
					if kind == "fallback" {
						w.WriteHeader(400)
						return
					}
					fmt.Fprintf(w, xml, "<GetServicesResponse><Service><Namespace>"+medNS+"</Namespace><XAddr>"+v.URL+"/media</XAddr></Service></GetServicesResponse>")
				case strings.Contains(p, "GetCapabilities"):
					fmt.Fprintf(w, xml, "<GetCapabilitiesResponse><Capabilities><Media><XAddr>"+v.URL+"/media</XAddr></Media></Capabilities></GetCapabilitiesResponse>")
				case strings.Contains(p, "GetProfiles"):
					fmt.Fprintf(w, xml, `<GetProfilesResponse><Profiles token="hi"><Name>Main</Name><Width>1920</Width><Height>1080</Height></Profiles><Profiles token="lo"><Name>Sub</Name><Width>640</Width><Height>360</Height></Profiles></GetProfilesResponse>`)
				case strings.Contains(p, "GetStreamUri"):
					queried.Add(1)
					q := "sub"
					if strings.Contains(p, ">hi<") {
						q = "main"
					}
					fmt.Fprintf(w, xml, "<GetStreamUriResponse><MediaUri><Uri>rtsp://198.51.100.17:554/"+q+"</Uri></MediaUri></GetStreamUriResponse>")
				default:
					w.WriteHeader(400)
				}
			}))
			defer v.Close()
			for _, quality := range []string{"main", "sub"} {
				u, e := stream(context.Background(), v.URL, "user", "unshown-secret", quality)
				if e != nil || u.Hostname() != "127.0.0.1" || u.Path != "/"+quality {
					t.Fatalf("%s %v %v", quality, u, e)
				}
			}
			if queried.Load() != 2 {
				t.Fatal("two streams not resolved")
			}
		})
	}
}
func TestNoRedirect(t *testing.T) {
	count := 0
	d := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; w.WriteHeader(401) }))
	defer d.Close()
	v := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, d.URL, 307) }))
	defer v.Close()
	_, e := stream(context.Background(), v.URL, "test", "test", "sub")
	if e == nil || count != 0 {
		t.Fatal("redirect forwarded")
	}
}
