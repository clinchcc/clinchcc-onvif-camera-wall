#import "ONVIF.h"
#import <CommonCrypto/CommonDigest.h>
#import <Security/Security.h>
static NSString *const TD = @"http://www.onvif.org/ver10/device/wsdl";
static NSString *const TR = @"http://www.onvif.org/ver10/media/wsdl";
static NSString *const TT = @"http://www.onvif.org/ver10/schema";
static NSString *const WSSE = @"http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd";
static NSString *const WSU = @"http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd";
static NSError *problem(NSString *message) { return [NSError errorWithDomain:@"ONVIF" code:1 userInfo:@{NSLocalizedDescriptionKey:message}]; }
static NSString *xml(NSString *s) {
    for (NSArray *pair in @[@[@"&",@"&amp;"],@[@"<",@"&lt;"],@[@">",@"&gt;"],@[@"\"", @"&quot;"],@[@"'",@"&apos;"]]) s=[s stringByReplacingOccurrencesOfString:pair[0] withString:pair[1]];
    return s;
}
@interface Wire : NSObject <NSXMLParserDelegate>
@property(nonatomic,strong) NSMutableArray<NSString *> *stack;
@property(nonatomic,strong) NSMutableString *trace;
@property(nonatomic,strong) NSMutableArray *profiles;
@property(nonatomic,strong) NSMutableDictionary *profile;
@property(nonatomic,strong) NSMutableDictionary *service;
@property(nonatomic,strong) NSMutableArray *services;
@property(nonatomic,strong) NSString *capability;
@property(nonatomic,strong) NSString *uri;
@property BOOL fault;
@end
@implementation Wire
- (instancetype)init {
    if((self=[super init])){_stack=[NSMutableArray new];_trace=[NSMutableString new];_profiles=[NSMutableArray new];_services=[NSMutableArray new];}return self;
}
- (void)parser:(NSXMLParser *)p didStartElement:(NSString *)el namespaceURI:(NSString *)ns qualifiedName:(NSString *)q attributes:(NSDictionary *)at {
    [self.stack addObject:el]; [self.trace setString:@""];
    if ([el isEqual:@"Fault"]) self.fault=YES;
    if ([el isEqual:@"Profiles"] && [ns isEqual:TR] && [at[@"token"] length]) self.profile=[@{@"token":at[@"token"]} mutableCopy];
    if ([el isEqual:@"Service"] && [ns isEqual:TD]) self.service=[NSMutableDictionary new];
}
- (void)parser:(NSXMLParser *)p foundCharacters:(NSString *)s { [self.trace appendString:s]; }
- (void)parser:(NSXMLParser *)p foundCDATA:(NSData *)d { NSString *s=[[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding]; if(s)[self.trace appendString:s]; }
- (void)parser:(NSXMLParser *)p didEndElement:(NSString *)el namespaceURI:(NSString *)ns qualifiedName:(NSString *)q {
    NSString *s=[self.trace stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSString *parent=self.stack.count>1 ? self.stack[self.stack.count-2] : @"";
    if(self.profile && s.length){
        if([el isEqual:@"Name"] && [parent isEqual:@"Profiles"]) self.profile[@"name"]=s;
        if([el isEqual:@"Encoding"] && [parent isEqual:@"VideoEncoderConfiguration"]) self.profile[@"encoding"]=s;
        if(([el isEqual:@"Width"] || [el isEqual:@"Height"]) && [parent isEqual:@"Resolution"]) self.profile[el]=s;
    }
    if([el isEqual:@"Profiles"] && self.profile){[self.profiles addObject:self.profile]; self.profile=nil;}
    if(self.service && ([el isEqual:@"Namespace"] || [el isEqual:@"XAddr"]) && s.length) self.service[el]=s;
    if([el isEqual:@"Service"] && self.service){[self.services addObject:self.service]; self.service=nil;}
    if([el isEqual:@"XAddr"] && [parent isEqual:@"Media"] && s.length)self.capability=s;
    if([el isEqual:@"Uri"] && [parent isEqual:@"MediaUri"] && s.length)self.uri=s;
    [self.stack removeLastObject]; [self.trace setString:@""];
}
@end
@interface ONVIF()
@property(nonatomic,strong) NSURL *endpoint, *media;
@property(nonatomic,strong) NSString *username, *password;
@end
@implementation ONVIF
- (instancetype)initWithEndpoint:(NSURL *)endpoint user:(NSString *)u password:(NSString *)p {
    if((self=[super init])){_endpoint=endpoint;_username=[u copy];_password=[p copy];}return self;
}
+ (NSURL *)safeURL:(NSString *)input protocols:(NSArray<NSString *> *)protocols {
    NSURLComponents *c=[NSURLComponents componentsWithString:[input stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet]];
    if(![protocols containsObject:c.scheme.lowercaseString ?: @""] || !c.host.length || c.fragment || c.user || c.password) return nil;
    return c.URL;
}
- (NSString *)security {
    if(!self.username.length)return @"";
    uint8_t bytes[20];
    if(SecRandomCopyBytes(kSecRandomDefault,sizeof bytes,bytes)!=errSecSuccess)return nil;
    NSData *nonce=[NSData dataWithBytes:bytes length:sizeof bytes];
    NSISO8601DateFormatter *format=[NSISO8601DateFormatter new];
    NSString *time=[format stringFromDate:NSDate.date];
    NSMutableData *d=[nonce mutableCopy];
    [d appendData:[time dataUsingEncoding:NSUTF8StringEncoding]];
    [d appendData:[self.password dataUsingEncoding:NSUTF8StringEncoding]];
    uint8_t digest[CC_SHA1_DIGEST_LENGTH];
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    CC_SHA1(d.bytes,(CC_LONG)d.length,digest);
#pragma clang diagnostic pop
    NSString *sha=[[NSData dataWithBytes:digest length:sizeof digest] base64EncodedStringWithOptions:0];
    return [NSString stringWithFormat:@"<s:Header><wsse:Security><wsse:UsernameToken><wsse:Username>%@</wsse:Username><wsse:Password Type=\"http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest\">%@</wsse:Password><wsse:Nonce EncodingType=\"http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary\">%@</wsse:Nonce><wsu:Created>%@</wsu:Created></wsse:UsernameToken></wsse:Security></s:Header>",xml(self.username),sha,[nonce base64EncodedStringWithOptions:0],time];
}
- (void)request:(NSString *)action ns:(NSString *)ns at:(NSURL *)url body:(NSString *)body reply:(void (^)(Wire *, NSError *))done {
    NSString *security=[self security];
    if(!security){done(nil,problem(@"无法创建认证随机数"));return;}
    NSString *soap=[NSString stringWithFormat:@"<?xml version=\"1.0\" encoding=\"UTF-8\"?><s:Envelope xmlns:s=\"http://www.w3.org/2003/05/soap-envelope\" xmlns:tds=\"%@\" xmlns:trt=\"%@\" xmlns:tt=\"%@\" xmlns:wsse=\"%@\" xmlns:wsu=\"%@\">%@<s:Body>%@</s:Body></s:Envelope>",TD,TR,TT,WSSE,WSU,security,body];
    NSMutableURLRequest *req=[NSMutableURLRequest requestWithURL:url cachePolicy:NSURLRequestReloadIgnoringLocalCacheData timeoutInterval:6];
    req.HTTPMethod=@"POST"; req.HTTPBody=[soap dataUsingEncoding:NSUTF8StringEncoding];
    [req setValue:[NSString stringWithFormat:@"application/soap+xml; charset=utf-8; action=\"%@/%@\"",ns,action] forHTTPHeaderField:@"Content-Type"];
    NSURLSessionConfiguration *config=NSURLSessionConfiguration.ephemeralSessionConfiguration;
    config.timeoutIntervalForResource=8; config.HTTPShouldSetCookies=NO; config.URLCredentialStorage=nil;
    NSURLSession *session=[NSURLSession sessionWithConfiguration:config delegate:self delegateQueue:nil];
    [[session dataTaskWithRequest:req completionHandler:^(NSData *data,NSURLResponse *response,NSError *error){
        [session finishTasksAndInvalidate];
        NSHTTPURLResponse *http=(NSHTTPURLResponse *)response;
        Wire *w=nil; NSError *failure=nil;
        if(error) failure=problem(@"无法连接摄像头。请检查地址、端口、局域网权限和证书。");
        else if(http.statusCode<200 || http.statusCode>=300) failure=problem([NSString stringWithFormat:@"摄像头返回 HTTP %ld。请检查 ONVIF 账户和路径。",(long)http.statusCode]);
        else if(data.length==0 || data.length>2*1024*1024) failure=problem(@"ONVIF 响应为空或超过上限");
        else {
            w=[Wire new]; NSXMLParser *parser=[[NSXMLParser alloc] initWithData:data];
            parser.delegate=w; parser.shouldProcessNamespaces=YES; parser.shouldResolveExternalEntities=NO;
            if(![parser parse] || w.fault){w=nil; failure=problem(@"ONVIF 请求未通过。请检查权限、摄像头时钟和 Media 1 支持。");}
        }
        dispatch_async(dispatch_get_main_queue(), ^{done(w,failure);});
    }] resume];
}
- (void)URLSession:(NSURLSession *)s task:(NSURLSessionTask *)t willPerformHTTPRedirection:(NSHTTPURLResponse *)r newRequest:(NSURLRequest *)req completionHandler:(void(^)(NSURLRequest *))done {done(nil);}
- (void)URLSession:(NSURLSession *)s task:(NSURLSessionTask *)task didReceiveChallenge:(NSURLAuthenticationChallenge *)challenge completionHandler:(void(^)(NSURLSessionAuthChallengeDisposition,NSURLCredential *))done {
    NSURLProtectionSpace *space=challenge.protectionSpace;
    if(!space.isProxy && [space.host.lowercaseString isEqual:self.endpoint.host.lowercaseString] && challenge.previousFailureCount==0 && self.username.length &&
       ([space.authenticationMethod isEqual:NSURLAuthenticationMethodHTTPBasic] || [space.authenticationMethod isEqual:NSURLAuthenticationMethodHTTPDigest]))
        done(NSURLSessionAuthChallengeUseCredential,[NSURLCredential credentialWithUser:self.username password:self.password persistence:NSURLCredentialPersistenceNone]);
    else done(NSURLSessionAuthChallengePerformDefaultHandling,nil);
}
// Never send credentials to a different advertised host. If a camera returns
// a wildcard/old interface IP, use the address explicitly entered by the operator.
- (NSURL *)boundURL:(NSString *)s protocols:(NSArray *)protocols {
    NSURL *u=[ONVIF safeURL:s ?: @"" protocols:protocols];
    if(!u)return nil;
    NSURLComponents *c=[NSURLComponents componentsWithURL:u resolvingAgainstBaseURL:NO];
    c.host=self.endpoint.host;
    if([self.endpoint.scheme.lowercaseString isEqual:@"https"] && [c.scheme.lowercaseString isEqual:@"http"])return nil;
    return c.URL;
}
- (void)loadProfiles:(ONVIFReply)done {
    [self request:@"GetProfiles" ns:TR at:self.media body:@"<trt:GetProfiles/>" reply:^(Wire *w,NSError *e){
        if(w.profiles.count)done(w.profiles,nil);
        else done(nil,e ?: problem(@"没有可用的 Media 1 配置。可尝试直接添加 RTSP。"));
    }];
}
- (void)profiles:(ONVIFReply)done {
    [self request:@"GetServices" ns:TD at:self.endpoint body:@"<tds:GetServices><tds:IncludeCapability>false</tds:IncludeCapability></tds:GetServices>" reply:^(Wire *w,NSError *e){
        for(NSDictionary *item in w.services)if([item[@"Namespace"] isEqual:TR]){
            self.media=[self boundURL:item[@"XAddr"] protocols:@[@"http",@"https"]];
            if(self.media){[self loadProfiles:done];return;}
        }
        [self request:@"GetCapabilities" ns:TD at:self.endpoint body:@"<tds:GetCapabilities><tds:Category>Media</tds:Category></tds:GetCapabilities>" reply:^(Wire *fallback,NSError *e2){
            self.media=[self boundURL:fallback.capability protocols:@[@"http",@"https"]];
            if(!self.media){done(nil,e2 ?: e ?: problem(@"找不到 Media 1 服务；可以用直接 RTSP。"));return;}
            [self loadProfiles:done];
        }];
    }];
}
- (void)streamFor:(NSString *)token reply:(ONVIFReply)done {
    if(!self.media){done(nil,problem(@"请先获取 ONVIF 配置"));return;}
    NSString *q=[NSString stringWithFormat:@"<trt:GetStreamUri><trt:StreamSetup><tt:Stream>RTP-Unicast</tt:Stream><tt:Transport><tt:Protocol>RTSP</tt:Protocol></tt:Transport></trt:StreamSetup><trt:ProfileToken>%@</trt:ProfileToken></trt:GetStreamUri>",xml(token)];
    [self request:@"GetStreamUri" ns:TR at:self.media body:q reply:^(Wire *w,NSError *e){
        NSURL *u=[self boundURL:w.uri protocols:@[@"rtsp",@"rtsps"]];
        done(u,u ? nil : (e ?: problem(@"摄像头没有返回有效的 RTSP 地址")));
    }];
}
@end
