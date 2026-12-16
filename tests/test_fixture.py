"""Portable test of the loopback fixture, not a test of the native Mac code."""
import base64
import hashlib
import datetime
import threading
import urllib.request
import urllib.error
import unittest
from contextlib import contextmanager
from xml.etree import ElementTree as ET
from mock_onvif import Mock, ThreadingHTTPServer, SOAP, TD, TR, TT, WSSE, WSU

@contextmanager
def fixture(auth, fallback, advertise):
    with ThreadingHTTPServer(("127.0.0.1", 0), Mock) as s:
        s.auth, s.fallback, s.advertise_host, s.rtsp_port = auth, fallback, advertise, 18554
        worker = threading.Thread(target=s.serve_forever, daemon=True)
        worker.start()
        try:
            yield "http://127.0.0.1:" + str(s.server_port)
        finally:
            s.shutdown()
            worker.join()

def probe(base, service, op, body="", password=None):
    header = ""
    if password is not None:
        nonce = b"fixture-only-nonce"
        time = datetime.datetime.now(datetime.timezone.utc).isoformat()
        digest = base64.b64encode(hashlib.sha1(nonce + time.encode() + password.encode()).digest()).decode()
        header = f"<s:Header><wsse:Security><wsse:UsernameToken><wsse:Username>demo</wsse:Username><wsse:Password>{digest}</wsse:Password><wsse:Nonce>{base64.b64encode(nonce).decode()}</wsse:Nonce><wsu:Created>{time}</wsu:Created></wsse:UsernameToken></wsse:Security></s:Header>"
    prefix = "tds" if service == "device" else "trt"
    wire = f'<s:Envelope xmlns:s="{SOAP}" xmlns:tds="{TD}" xmlns:trt="{TR}" xmlns:tt="{TT}" xmlns:wsse="{WSSE}" xmlns:wsu="{WSU}">{header}<s:Body><{prefix}:{op}>{body}</{prefix}:{op}></s:Body></s:Envelope>'
    req = urllib.request.Request(f"{base}/onvif/{service}_service", wire.encode(), {"Content-Type": "application/soap+xml"})
    with urllib.request.urlopen(req, timeout=4) as r:
        return ET.fromstring(r.read())

class FixtureTests(unittest.TestCase):
    def test_open_getservices(self):
        with fixture(False, False, "127.0.0.1") as base:
            self.assertEqual(probe(base,"device","GetServices").findtext(f".//{{{TD}}}XAddr"),base+"/onvif/media_service")
            profiles=probe(base,"media","GetProfiles").findall(f".//{{{TR}}}Profiles")
            self.assertEqual([p.get("token") for p in profiles],["north","south"])
    def test_secure_fallback_and_distinct_streams(self):
        with fixture(True, True, "192.0.2.17") as base:
            options = {"password":"mock-demo"}
            with self.assertRaises(urllib.error.HTTPError) as wrong:
                probe(base,"media","GetProfiles",password="wrong")
            self.assertEqual(wrong.exception.code,401)
            with self.assertRaises(urllib.error.HTTPError) as fallback:
                probe(base,"device","GetServices",**options)
            self.assertEqual(fallback.exception.code,400)
            self.assertEqual(probe(base,"device","GetCapabilities",**options).findtext(f".//{{{TT}}}XAddr"),base+"/onvif/media_service")
            for token in ("north","south"):
                uri=probe(base,"media","GetStreamUri",f"<trt:ProfileToken>{token}</trt:ProfileToken>",**options).findtext(f".//{{{TT}}}Uri")
                self.assertEqual(uri,f"rtsp://192.0.2.17:18554/{token}")
if __name__=="__main__":unittest.main()
