#!/usr/bin/env python3
"""Loopback-only ONVIF Media 1 mock, with two selectable RTSP profiles."""
import argparse
import base64
import binascii
import hashlib
import hmac
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from xml.etree import ElementTree as ET
from xml.sax.saxutils import escape

TD = 'http://www.onvif.org/ver10/device/wsdl'
TR = 'http://www.onvif.org/ver10/media/wsdl'
TT = 'http://www.onvif.org/ver10/schema'
SOAP = 'http://www.w3.org/2003/05/soap-envelope'
WSSE = 'http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd'
WSU = 'http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd'
PREFIX = f'<s:Envelope xmlns:s="{SOAP}" xmlns:tds="{TD}" xmlns:trt="{TR}" xmlns:tt="{TT}"><s:Body>'
SUFFIX = '</s:Body></s:Envelope>'
PROFILE = ('<trt:Profiles token="{token}" fixed="true"><tt:Name>{label}</tt:Name>'
    '<tt:VideoEncoderConfiguration token="encoder-{token}"><tt:Name>H264</tt:Name>'
    '<tt:UseCount>1</tt:UseCount><tt:Encoding>H264</tt:Encoding><tt:Resolution>'
    '<tt:Width>384</tt:Width><tt:Height>216</tt:Height></tt:Resolution>'
    '</tt:VideoEncoderConfiguration></trt:Profiles>')

class Mock(BaseHTTPRequestHandler):
    def log_message(self, *_): pass
    def emit(self, status, data=''):
        raw=data.encode()
        self.send_response(status)
        self.send_header('Content-Type','application/soap+xml; charset=utf-8')
        self.send_header('Content-Length',str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)
    def do_POST(self):
        if self.path not in ('/onvif/device_service','/onvif/media_service'):
            return self.emit(404)
        try:
            n=int(self.headers.get('Content-Length','0'))
            if not 0<n<=65536:
                return self.emit(413)
            env=ET.fromstring(self.rfile.read(n))
            req, = env.find(f'{{{SOAP}}}Body')
        except (ET.ParseError, ValueError, AttributeError, TypeError):
            return self.emit(400)
        if self.server.auth:
            t=env.find(f'.//{{{WSSE}}}UsernameToken')
            try:
                u=t.findtext(f'{{{WSSE}}}Username')
                pw=t.findtext(f'{{{WSSE}}}Password')
                nonce=base64.b64decode(t.findtext(f'{{{WSSE}}}Nonce'),validate=True)
                date=t.findtext(f'{{{WSU}}}Created')
                digest=base64.b64encode(hashlib.sha1(nonce+date.encode()+b'mock-demo').digest()).decode()
                if u!='demo' or not pw or not hmac.compare_digest(pw,digest):
                    raise ValueError
            except (AttributeError, ValueError, binascii.Error, TypeError):
                return self.emit(401)
        sv=f'http://127.0.0.1:{self.server.server_port}/onvif/media_service'
        if req.tag==f'{{{TD}}}GetServices' and not self.server.fallback:
            reply=f'<tds:GetServicesResponse><tds:Service><tds:Namespace>{TR}</tds:Namespace><tds:XAddr>{sv}</tds:XAddr></tds:Service></tds:GetServicesResponse>'
        elif req.tag==f'{{{TD}}}GetCapabilities':
            reply=f'<tds:GetCapabilitiesResponse><tds:Capabilities><tt:Media><tt:XAddr>{sv}</tt:XAddr></tt:Media></tds:Capabilities></tds:GetCapabilitiesResponse>'
        elif req.tag==f'{{{TR}}}GetProfiles' and self.path.endswith('/media_service'):
            reply='<trt:GetProfilesResponse>'+PROFILE.format(token='north',label='North · 动态格')+PROFILE.format(token='south',label='South · 彩条')+'</trt:GetProfilesResponse>'
        elif req.tag==f'{{{TR}}}GetStreamUri' and self.path.endswith('/media_service'):
            token=req.findtext(f'{{{TR}}}ProfileToken')
            if token not in ('north','south'):
                return self.emit(400)
            path=f'rtsp://{self.server.advertise_host}:{self.server.rtsp_port}/{token}'
            reply=f'<trt:GetStreamUriResponse><trt:MediaUri><tt:Uri>{escape(path)}</tt:Uri><tt:InvalidAfterConnect>false</tt:InvalidAfterConnect><tt:InvalidAfterReboot>false</tt:InvalidAfterReboot><tt:Timeout>PT0S</tt:Timeout></trt:MediaUri></trt:GetStreamUriResponse>'
        else:
            return self.emit(400)
        self.emit(200,PREFIX+reply+SUFFIX)
    
def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--port',type=int,default=18080)
    p.add_argument('--rtsp-port',type=int,default=18554)
    p.add_argument('--auth',action='store_true',help='require WSSE demo / mock-demo')
    p.add_argument('--fallback',action='store_true',help='return HTTP 400 to GetServices')
    p.add_argument('--advertise-host',default='127.0.0.1',choices=['127.0.0.1','192.0.2.17'])
    args=p.parse_args()
    with ThreadingHTTPServer(('127.0.0.1',args.port),Mock) as server:
        server.rtsp_port=args.rtsp_port
        server.auth=args.auth
        server.fallback=args.fallback
        server.advertise_host=args.advertise_host
        print(f'http://127.0.0.1:{server.server_port}/onvif/device_service',flush=True)
        try: server.serve_forever()
        except KeyboardInterrupt: pass
if __name__=='__main__': main()
