package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const devNS = "http://www.onvif.org/ver10/device/wsdl"
const medNS = "http://www.onvif.org/ver10/media/wsdl"
const soapNS = "http://www.w3.org/2003/05/soap-envelope"

type Camera struct {
	Name, Address, User, Secret, Profile string
	OwnRow bool `json:"ownRow,omitempty"`
}
type Profile struct {
	Token, Name   string
	Width, Height int
}
type CameraError struct {
	Stage  string
	Status int
	Tip    string
}

func (e *CameraError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("%s · HTTP %d：%s", e.Stage, e.Status, e.Tip)
	}
	return e.Stage + "：" + e.Tip
}
func escaped(s string) string { var b bytes.Buffer; xml.EscapeText(&b, []byte(s)); return b.String() }
func nonce(n int) []byte {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return b
}
func parseAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New(tr("请输入摄像头地址", "Enter the camera address"))
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, e := url.Parse(s)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New(tr("地址无效；请把账号和密码填在独立栏位", "Invalid address. Enter username and password in the separate fields."))
	}
	switch u.Scheme {
	case "rtsp", "rtsps":
		return u, nil
	case "http", "https":
		if u.Path == "" || u.Path == "/" {
			u.Path = "/onvif/device_service"
		}
		return u, nil
	}
	return nil, errors.New(tr("地址仅支持 HTTP(S) 或 RTSP(S)", "Only HTTP(S) and RTSP(S) addresses are supported"))
}
func bind(u *url.URL, s string, stream bool) (*url.URL, error) {
	v, e := url.Parse(strings.TrimSpace(s))
	if e != nil || v.User != nil || v.Hostname() == "" {
		return nil, errors.New(tr("设备返回的地址无效", "The device returned an invalid address"))
	}
	if stream {
		if v.Scheme != "rtsp" && v.Scheme != "rtsps" {
			return nil, errors.New(tr("设备未返回 RTSP 地址", "The device did not return an RTSP address"))
		}
	} else if (v.Scheme != "https" && v.Scheme != "http") || (u.Scheme == "https" && v.Scheme != "https") {
		return nil, errors.New(tr("拒绝不安全的媒体服务地址", "Insecure media service address rejected"))
	}
	if !strings.EqualFold(v.Hostname(), u.Hostname()) {
		h := u.Hostname()
		if strings.Contains(h, ":") {
			h = "[" + h + "]"
		}
		if p := v.Port(); p != "" {
			h += ":" + p
		}
		v.Host = h
	}
	v.Fragment = ""
	return v, nil
}

var authKV = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]*)\s*=\s*(?:"([^"]*)"|([^,\s]+))`)

func digestAuth(raw string, u *url.URL, user, pass string) (string, error) {
	i := strings.Index(strings.ToLower(raw), "digest ")
	if i < 0 {
		return "", errors.New(tr("设备没有提供 Digest 认证", "The device did not offer Digest authentication"))
	}
	m := map[string]string{}
	for _, v := range authKV.FindAllStringSubmatch(raw[i+7:], -1) {
		val := v[2]
		if val == "" {
			val = v[3]
		}
		m[strings.ToLower(v[1])] = val
	}
	if m["nonce"] == "" {
		return "", errors.New(tr("设备未提供认证随机值", "The device did not send an authentication nonce"))
	}
	alg := strings.ToUpper(m["algorithm"])
	if alg == "" {
		alg = "MD5"
	}
	var hash func(string) string
	switch alg {
	case "MD5", "MD5-SESS":
		hash = func(s string) string { return fmt.Sprintf("%x", md5.Sum([]byte(s))) }
	case "SHA-256", "SHA-256-SESS":
		hash = func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	default:
		return "", errors.New(tr("设备的 Digest 算法不支持", "The device's Digest algorithm is not supported"))
	}
	qop := ""
	if m["qop"] != "" {
		for _, q := range strings.Split(m["qop"], ",") {
			if strings.TrimSpace(q) == "auth" {
				qop = "auth"
			}
		}
		if qop == "" {
			return "", errors.New(tr("仅支持 Digest qop=auth", "Only Digest qop=auth is supported"))
		}
	}
	c := hex.EncodeToString(nonce(12))
	n := m["nonce"]
	a := hash(user + ":" + m["realm"] + ":" + pass)
	if strings.HasSuffix(alg, "-SESS") {
		a = hash(a + ":" + n + ":" + c)
	}
	uri := u.RequestURI()
	b := hash("POST:" + uri)
	x := a + ":" + n + ":"
	if qop != "" {
		x += "00000001:" + c + ":" + qop + ":"
	}
	rsp := hash(x + b)
	quoted := strconv.Quote
	res := "Digest username=" + quoted(user) + ", realm=" + quoted(m["realm"]) + ", nonce=" + quoted(n) + ", uri=" + quoted(uri) + ", response=" + quoted(rsp) + ", algorithm=" + alg
	if qop != "" {
		res += ", qop=auth, nc=00000001, cnonce=" + quoted(c)
	} else if strings.HasSuffix(alg, "-SESS") {
		res += ", cnonce=" + quoted(c)
	}
	if m["opaque"] != "" {
		res += ", opaque=" + quoted(m["opaque"])
	}
	return res, nil
}
func soapHeader(user, pass string) string {
	if user == "" {
		return ""
	}
	raw := nonce(20)
	date := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	h := sha1.New()
	h.Write(raw)
	h.Write([]byte(date + pass))
	return `<s:Header><wsse:Security><wsse:UsernameToken><wsse:Username>` + escaped(user) + `</wsse:Username><wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + base64.StdEncoding.EncodeToString(h.Sum(nil)) + `</wsse:Password><wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(raw) + `</wsse:Nonce><wsu:Created>` + date + `</wsu:Created></wsse:UsernameToken></wsse:Security></s:Header>`
}

var hc = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(r *http.Request, v []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: false, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}}

type node struct {
	XMLName xml.Name
	Token   string `xml:"token,attr"`
	Text    string `xml:",chardata"`
	Child   []node `xml:",any"`
}

func (n node) find(name string) (node, bool) {
	if n.XMLName.Local == name {
		return n, true
	}
	for _, c := range n.Child {
		if a, b := c.find(name); b {
			return a, true
		}
	}
	return node{}, false
}
func (n node) get(name string) string { a, _ := n.find(name); return strings.TrimSpace(a.Text) }
func soap(ctx context.Context, u *url.URL, ns, action, body, user, pass string) (node, error) {
	stage := map[string]string{"GetServices": tr("查询设备服务", "Query device services"), "GetCapabilities": tr("查询设备能力", "Query device capabilities"), "GetProfiles": tr("读取码流列表", "List stream profiles"), "GetStreamUri": tr("读取视频地址", "Fetch stream address")}[action]
	var last error
	for style := 0; style < 2; style++ {
		sn := soapNS
		if style == 1 {
			sn = "http://schemas.xmlsoap.org/soap/envelope/"
		}
		payload := `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="` + sn + `" xmlns:d="` + devNS + `" xmlns:m="` + medNS + `" xmlns:t="http://www.onvif.org/ver10/schema" xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">` + soapHeader(user, pass) + "<s:Body>" + body + "</s:Body></s:Envelope>"
		auth := ""
		for tries := 0; tries < 2; tries++ {
			r, e := http.NewRequestWithContext(ctx, "POST", u.String(), strings.NewReader(payload))
			if e != nil {
				return node{}, &CameraError{stage, 0, tr("地址无效", "Invalid address")}
			}
			if style == 0 {
				r.Header.Set("Content-Type", `application/soap+xml; charset=utf-8; action="`+ns+"/"+action+`"`)
			} else {
				r.Header.Set("Content-Type", "text/xml; charset=utf-8")
				r.Header.Set("SOAPAction", strconv.Quote(ns+"/"+action))
			}
			if auth != "" {
				r.Header.Set("Authorization", auth)
			}
			resp, e := hc.Do(r)
			if e != nil {
				return node{}, &CameraError{stage, 0, tr("无法连接；请查局域网、IP、端口或证书", "Could not connect. Check the LAN, IP address, port or certificate.")}
			}
			v, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			resp.Body.Close()
			if e != nil {
				return node{}, &CameraError{stage, 0, tr("设备中断响应", "The device interrupted its response")}
			}
			code := resp.StatusCode
			if code == 401 && tries == 0 && user != "" {
				headers := resp.Header.Values("WWW-Authenticate")
				for _, line := range headers {
					if a, _ := digestAuth(line, u, user, pass); a != "" {
						auth = a
						break
					}
				}
				if auth == "" {
					for _, line := range headers {
						if strings.Contains(strings.ToLower(line), "basic") {
							auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
							break
						}
					}
				}
				if auth != "" {
					continue
				}
			}
			switch code {
			case 401, 403:
				return node{}, &CameraError{stage, code, tr("请检查设备的摄像头账号或 ONVIF 权限", "Check the camera account and ONVIF permissions")}
			case 400, 415:
				last = &CameraError{stage, code, tr("设备拒绝 ONVIF 请求；核对服务端口，或改用 RTSP", "The device rejected ONVIF. Check the service port or use RTSP.")}
			case 404:
				return node{}, &CameraError{stage, code, tr("未找到 ONVIF 服务；请核对路径和端口", "ONVIF service not found. Check the path and port.")}
			default:
				var n node
				if xml.Unmarshal(v, &n) != nil || n.XMLName.Local != "Envelope" {
					return node{}, &CameraError{stage, code, tr("不是有效的 ONVIF 响应；检查端口或路径", "Invalid ONVIF response. Check the port or path.")}
				}
				if f, ok := n.find("Fault"); ok {
					value := strings.ToLower(f.get("Subcode"))
					if value == "" {
						value = strings.ToLower(f.get("Value"))
					}
					x := tr("设备返回 SOAP 错误；请检查 ONVIF 权限和设备时间", "The device returned a SOAP error. Check ONVIF permissions and the device clock.")
					if strings.Contains(value, "notauthorized") {
						x = tr("设备拒绝认证；检查摄像头账号、权限和设备时间", "The device rejected authentication. Check the camera account, permissions and clock.")
					}
					return node{}, &CameraError{stage, code, x}
				}
				if code >= 200 && code < 300 {
					return n, nil
				}
				return node{}, &CameraError{stage, code, tr("设备返回错误", "The device returned an error")}
			}
			break
		}
	}
	return node{}, last
}
func discover(ctx context.Context, u *url.URL, user, pass string) (*url.URL, []Profile, error) {
	n, e1 := soap(ctx, u, devNS, "GetServices", "<d:GetServices><d:IncludeCapability>false</d:IncludeCapability></d:GetServices>", user, pass)
	var target string
	if a, ok := n.find("GetServicesResponse"); ok {
		for _, s := range a.Child {
			if s.XMLName.Local == "Service" && s.get("Namespace") == medNS {
				target = s.get("XAddr")
				break
			}
		}
	}
	if target == "" {
		n, e := soap(ctx, u, devNS, "GetCapabilities", "<d:GetCapabilities><d:Category>Media</d:Category></d:GetCapabilities>", user, pass)
		if e != nil {
			var ct *CameraError
			if errors.As(e1, &ct) && (ct.Status == 401 || ct.Status == 403) {
				return nil, nil, e1
			}
			return nil, nil, e
		}
		if a, ok := n.find("Media"); ok {
			target = a.get("XAddr")
		}
	}
	if target == "" {
		return nil, nil, errors.New(tr("设备没有 ONVIF Media1 服务；请改填 RTSP", "No ONVIF Media1 service found. Use an RTSP address instead."))
	}
	m, e := bind(u, target, false)
	if e != nil {
		return nil, nil, e
	}
	n, e = soap(ctx, m, medNS, "GetProfiles", "<m:GetProfiles/>", user, pass)
	if e != nil {
		return nil, nil, e
	}
	a, _ := n.find("GetProfilesResponse")
	ps := []Profile{}
	for _, c := range a.Child {
		if c.XMLName.Local == "Profiles" && c.Token != "" {
			v, _ := strconv.Atoi(c.get("Width"))
			h, _ := strconv.Atoi(c.get("Height"))
			ps = append(ps, Profile{c.Token, c.get("Name"), v, h})
		}
	}
	if len(ps) == 0 {
		return nil, nil, errors.New(tr("设备未提供可用码流；请尝试 RTSP", "No usable stream returned. Try RTSP."))
	}
	return m, ps, nil
}
func stream(ctx context.Context, address, user, pass, quality string) (*url.URL, error) {
	u, e := parseAddress(address)
	if e != nil {
		return nil, e
	}
	if strings.HasPrefix(u.Scheme, "rtsp") {
		return u, nil
	}
	m, p, e := discover(ctx, u, user, pass)
	if e != nil {
		return nil, e
	}
	// Known-size profiles first, then stable by the camera's order.
	sort.SliceStable(p, func(i, j int) bool {
		a, b := p[i].Width*p[i].Height, p[j].Width*p[j].Height
		if a == 0 || b == 0 {
			return a > b
		}
		if quality == "main" {
			return a > b
		}
		return a < b
	})
	token := p[0].Token
	for _, v := range p {
		if quality == v.Token {
			token = v.Token
			break
		}
	}
	body := `<m:GetStreamUri><m:StreamSetup><t:Stream>RTP-Unicast</t:Stream><t:Transport><t:Protocol>RTSP</t:Protocol></t:Transport></m:StreamSetup><m:ProfileToken>` + escaped(token) + `</m:ProfileToken></m:GetStreamUri>`
	n, e := soap(ctx, m, medNS, "GetStreamUri", body, user, pass)
	if e != nil {
		return nil, e
	}
	return bind(u, n.get("Uri"), true)
}
