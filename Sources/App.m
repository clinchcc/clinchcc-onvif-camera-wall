#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <IOKit/pwr_mgt/IOPMLib.h>
#import "ONVIF.h"
#import "Playback.h"
#import "Vault.h"
static const NSUInteger maxCameras=16;
static NSUserDefaults *settings(void){
    if([NSProcessInfo.processInfo.arguments containsObject:@"--capture-demo"]) { static NSUserDefaults *demo; if(!demo)demo=[[NSUserDefaults alloc] initWithSuiteName:@"com.lvruan.onvif-wall.capture"]; return demo; }
    if([NSProcessInfo.processInfo.arguments containsObject:@"--ui-smoke"] || [NSProcessInfo.processInfo.arguments containsObject:@"--play-smoke"]) {
        static NSUserDefaults *isolated; if(!isolated)isolated=[[NSUserDefaults alloc] initWithSuiteName:@"com.lvruan.onvif-wall.smoke"]; return isolated;
    }
    return NSUserDefaults.standardUserDefaults;
}
static NSButton *button(NSString *title,id target,SEL action){
    NSButton *b=[NSButton buttonWithTitle:title target:target action:action]; b.bezelStyle=NSBezelStyleRounded;return b;
}
static NSTextField *text(NSString *value){return [NSTextField labelWithString:value ?: @""];}
static NSURL *deviceAddress(NSString *value){
    if(!value.length)return nil;
    if(![value containsString:@"://"])value=[@"http://" stringByAppendingString:value];
    NSURL *u=[ONVIF safeURL:value protocols:@[@"http",@"https"]];
    if(!u || u.path.length>1)return u;
    NSURLComponents *c=[NSURLComponents componentsWithURL:u resolvingAgainstBaseURL:NO];
    c.path=@"/onvif/device_service";return c.URL;
}
static void frame(NSView *view, CGFloat x,CGFloat y,CGFloat width,CGFloat height){view.frame=NSMakeRect(x,y,width,height);}
static void alert(NSString *headline, NSString *details){
    NSAlert *a=[NSAlert new];a.messageText=headline;a.informativeText=details;[a runModal];
}
@interface Tile : NSView
@property(nonatomic,strong) NSMutableDictionary *data;
@property(nonatomic,strong) NSView *video;
@property(nonatomic,strong) Playback *player;
@property(nonatomic,strong) NSTextField *title, *state;
@property(nonatomic,strong) NSDate *since;
@property(nonatomic) BOOL searching, paused, triedFallback;
@property(nonatomic) NSUInteger epoch, retries;
@property(nonatomic,strong) NSButton *refresh, *edit, *remove, *pause;
@end
@implementation Tile
- (instancetype)initWithFrame:(NSRect)r {
    if((self=[super initWithFrame:r])){
        self.wantsLayer=YES;
        self.layer.backgroundColor=[NSColor colorWithSRGBRed:.08 green:.105 blue:.15 alpha:1].CGColor;
        self.layer.cornerRadius=10;
        self.layer.masksToBounds=YES;
        self.video=[NSView new];self.video.wantsLayer=YES;self.video.layer.backgroundColor=NSColor.blackColor.CGColor;
        [self addSubview:self.video];self.player=[[Playback alloc] initWithView:self.video];
        self.title=text(@"");self.title.font=[NSFont systemFontOfSize:13 weight:NSFontWeightSemibold];self.title.textColor=NSColor.whiteColor;
        self.title.lineBreakMode=NSLineBreakByTruncatingTail;[self addSubview:self.title];
        self.state=text(@"未连接");self.state.textColor=[NSColor colorWithSRGBRed:.50 green:.80 blue:.83 alpha:1];
        self.state.font=[NSFont monospacedSystemFontOfSize:10 weight:NSFontWeightRegular];self.state.lineBreakMode=NSLineBreakByTruncatingTail;
        self.state.maximumNumberOfLines=1;[self addSubview:self.state];
    }
    return self;
}
- (void)layout {
    [super layout];CGFloat w=NSWidth(self.bounds),h=NSHeight(self.bounds);
    frame(self.video,0,29,w,MAX(h-56,1)); frame(self.title,9,h-23,MAX(w-18,1),17);
    frame(self.state,9,8,MAX(w-137,20),14);
    NSUInteger i=0;
    for(NSButton *b in @[self.remove ?: [NSButton new],self.edit ?: [NSButton new],self.refresh ?: [NSButton new],self.pause ?: [NSButton new]]){frame(b,w-30-27*i,4,26,22);i++;}
}
@end

#if WALL_CAPTURE
static void quad(NSColor *c, NSPoint a, NSPoint b, NSPoint d, NSPoint e){
    [c setFill];NSBezierPath *p=[NSBezierPath bezierPath];[p moveToPoint:a];[p lineToPoint:b];[p lineToPoint:d];[p lineToPoint:e];[p closePath];[p fill];
}
@interface CaptureScene : NSView
@property NSUInteger cameraIndex;
@end
@implementation CaptureScene
- (void)drawRect:(NSRect)dirty {
    CGFloat w=self.bounds.size.width,h=self.bounds.size.height;
    NSArray *tones=@[@[@0.19,@0.36,@0.45],@[@0.26,@0.38,@0.31],@[@0.32,@0.31,@0.44],@[@0.43,@0.34,@0.24]];
    NSArray *t=tones[self.cameraIndex%tones.count];
    CGFloat r=[t[0] doubleValue],g=[t[1] doubleValue],b=[t[2] doubleValue];
    NSColor *(^mix)(CGFloat)=^NSColor *(CGFloat k){return [NSColor colorWithSRGBRed:r*k green:g*k blue:b*k alpha:1];};
    [[[NSGradient alloc] initWithStartingColor:mix(.40) endingColor:mix(1.15)] drawInRect:self.bounds angle:90];
    quad(mix(.6),NSMakePoint(0,0),NSMakePoint(w,0),NSMakePoint(w*.67,h*.42),NSMakePoint(w*.36,h*.42));
    quad(mix(.76),NSMakePoint(0,0),NSMakePoint(w*.36,h*.42),NSMakePoint(w*.36,h*.78),NSMakePoint(0,h));
    quad(mix(.53),NSMakePoint(w,0),NSMakePoint(w,h),NSMakePoint(w*.67,h*.78),NSMakePoint(w*.67,h*.42));
    quad(mix(.83),NSMakePoint(w*.36,h*.42),NSMakePoint(w*.67,h*.42),NSMakePoint(w*.67,h*.78),NSMakePoint(w*.36,h*.78));
    [mix(.45) setFill];NSRectFill(NSMakeRect(w*.47,h*.42,w*.11,h*.24));
    for(int j=0;j<5;j++){
        CGFloat y=h*(.07+j*.068);[mix(.7+j*.023) setFill];
        NSRectFill(NSMakeRect(w*(.05+j*.055),y,w*(.9-j*.11),1.1));
    }
    for(int j=0;j<3;j++){
        CGFloat x=w*(.065+.075*j);
        [mix(.92) setFill];NSRectFill(NSMakeRect(x,h*(.40+.04*j),w*.053,h*(.31-.033*j)));
    }
    for(int j=0;j<4;j++){
        CGFloat x=w*(.72+.066*j);[mix(1.1) setFill];
        NSRectFill(NSMakeRect(x,h*(.43-.048*j),w*.035,h*(.12+.051*j)));
    }
    [mix(1.66) setFill]; NSRectFill(NSMakeRect(w*.43,h*.82,w*.17,2.0));
    NSDictionary *meta=@{NSFontAttributeName:[NSFont monospacedSystemFontOfSize:10 weight:NSFontWeightMedium],NSForegroundColorAttributeName:[NSColor colorWithWhite:.93 alpha:.9]};
    [[NSString stringWithFormat:@"DEMO  /  CAM %02lu",(unsigned long)self.cameraIndex+1] drawAtPoint:NSMakePoint(12,h-20) withAttributes:meta];
    [@"SIMULATED FEED" drawAtPoint:NSMakePoint(12,9) withAttributes:meta];
}
@end
#endif

@interface Wall : NSObject <NSApplicationDelegate,NSWindowDelegate>
@property(nonatomic,strong) NSWindow *window;
@property(nonatomic,strong) NSView *tiles;
@property(nonatomic,strong) NSStackView *bar;
@property(nonatomic,strong) NSTextField *summary, *empty, *credit;
@property(nonatomic,strong) NSButton *pin, *lock, *awake, *add;
@property(nonatomic,strong) NSMutableArray<Tile *> *cameras;
@property(nonatomic,strong) NSTimer *timer;
@property(nonatomic) IOPMAssertionID assertion;
@property(nonatomic) BOOL locked, pinOn, shuttingDown;
@end
@implementation Wall
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    self.cameras=[NSMutableArray new];
    self.window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,1088,672)
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title=@"ONVIF 摄像墙";self.window.releasedWhenClosed=NO;self.window.delegate=self;self.window.minSize=NSMakeSize(740,510);
    self.window.appearance=[NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    [self.window center]; [self.window setFrameAutosaveName:@"ONVIFWall.main"];
    NSView *root=self.window.contentView;root.wantsLayer=YES;
    root.layer.backgroundColor=[NSColor colorWithSRGBRed:.05 green:.066 blue:.10 alpha:1].CGColor;
    self.tiles=[NSView new]; [root addSubview:self.tiles];
    self.empty=text(@"还没有摄像头。点「＋ 添加」填写 ONVIF 地址或 RTSP。");
    self.empty.font=[NSFont systemFontOfSize:19 weight:NSFontWeightMedium];self.empty.alignment=NSTextAlignmentCenter;
    self.empty.textColor=NSColor.secondaryLabelColor;[root addSubview:self.empty];
    self.summary=text(@""); self.summary.textColor=NSColor.secondaryLabelColor;[root addSubview:self.summary];
    self.credit=text(@"");self.credit.allowsEditingTextAttributes=YES; self.credit.selectable=YES;
    self.credit.attributedStringValue=[[NSAttributedString alloc]initWithString:@"lvruan.com" attributes:@{NSLinkAttributeName:[NSURL URLWithString:@"https://lvruan.com/"]}];
    [root addSubview:self.credit];
    self.bar=[NSStackView new];self.bar.orientation=NSUserInterfaceLayoutOrientationHorizontal;self.bar.spacing=8;self.bar.alignment=NSLayoutAttributeCenterY;
    [root addSubview:self.bar];
    self.add=button(@"＋ 添加",self,@selector(addCamera:));
    self.pin=[NSButton checkboxWithTitle:@"置顶" target:self action:@selector(togglePin:)];
    self.lock=[NSButton checkboxWithTitle:@"锁定窗口" target:self action:@selector(toggleLock:)];
    self.awake=[NSButton checkboxWithTitle:@"保持亮屏" target:self action:@selector(toggleAwake:)];
    self.pin.toolTip=@"窗口浮在普通窗口之上";
    self.lock.toolTip=@"锁定窗口位置和大小，不影响摄像头控制";
    self.awake.toolTip=@"阻止因闲置熄屏；不阻止手动睡眠或合盖";
    for(NSView *v in @[self.add,button(@"全部重连",self,@selector(refreshAll:)),self.pin,self.lock,self.awake]) [self.bar addArrangedSubview:v];
    [self setupMenu];
    for(NSDictionary *camera in [settings() arrayForKey:@"cameras"]){
        if(self.cameras.count>=maxCameras)break;
        if([camera isKindOfClass:NSDictionary.class] && [camera[@"id"] isKindOfClass:NSString.class]) [self insertCamera:[camera mutableCopy]];
    }
    self.pin.state=[settings() boolForKey:@"pin"] ? NSControlStateValueOn : NSControlStateValueOff;
    [self togglePin:self.pin];
    self.lock.state=[settings() boolForKey:@"lock"] ? NSControlStateValueOn : NSControlStateValueOff;
    [self toggleLock:self.lock];
    self.awake.state=NSControlStateValueOff;
    [self layout]; [self.window makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES];
    __weak Wall *weak=self;
    self.timer=[NSTimer scheduledTimerWithTimeInterval:1 repeats:YES block:^(NSTimer *t){[weak tick];}];
    if([[NSProcessInfo processInfo].arguments containsObject:@"--ui-smoke"]){
        [self uiSmoke];return;
    }
    if([[NSProcessInfo processInfo].arguments containsObject:@"--play-smoke"]){[self playSmoke];return;}
#if WALL_CAPTURE
    if([NSProcessInfo.processInfo.arguments containsObject:@"--capture-demo"]){[self captureDemo];return;}
#endif
    if(self.cameras.count)[self refreshAll:nil];
}
- (void)setupMenu {
    NSMenu *main=[NSMenu new];NSMenuItem *app=[NSMenuItem new];[main addItem:app];
    NSMenu *menu=[[NSMenu alloc]initWithTitle:@"ONVIF 摄像墙"];app.submenu=menu;NSApp.mainMenu=main;
    for(NSArray *entry in @[@[@"关于 ONVIF 摄像墙",NSStringFromSelector(@selector(about:)),@""],@[@"访问 lvruan.com",NSStringFromSelector(@selector(website:)),@""],@[@"下载 Apple Silicon VLC",NSStringFromSelector(@selector(getVLC:)),@""],@[@"检查 VLC 播放引擎",NSStringFromSelector(@selector(checkVLC:)),@""],@[@"退出 ONVIF 摄像墙",NSStringFromSelector(@selector(terminate:)),@"q"]]){
        SEL sel=NSSelectorFromString(entry[1]);
        NSMenuItem *item=[[NSMenuItem alloc]initWithTitle:entry[0] action:sel keyEquivalent:entry[2]];item.target=sel==@selector(terminate:) ? NSApp : self;
        [menu addItem:item];
    }
    NSMenuItem *edit=[NSMenuItem new];[main addItem:edit];edit.submenu=[[NSMenu alloc]initWithTitle:@"编辑"];
    for(NSArray *e in @[@[@"撤销",@"undo:",@"z"],@[@"剪切",@"cut:",@"x"],@[@"复制",@"copy:",@"c"],@[@"粘贴",@"paste:",@"v"],@[@"全选",@"selectAll:",@"a"]])
        [edit.submenu addItemWithTitle:e[0] action:NSSelectorFromString(e[1]) keyEquivalent:e[2]];
}
- (void)website:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://lvruan.com/"]]; }
- (void)getVLC:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://www.videolan.org/vlc/download-macosx.html"]]; }
- (void)checkVLC:(id)sender { alert(@"VLC 播放引擎", [Playback diagnostic]); [self layout]; }
- (void)about:(id)sender {
    NSAlert *a=[NSAlert new];a.messageText=[NSString stringWithFormat:@"ONVIF 摄像墙 · %@",[NSBundle.mainBundle objectForInfoDictionaryKey:@"CFBundleShortVersionString"] ?: @"1.0.1"];
    a.informativeText=@"作者：lvruan.com\nApple Silicon · 本地多路摄像监看";
    [a addButtonWithTitle:@"好"];[a addButtonWithTitle:@"访问 lvruan.com"];
    if([a runModal]==NSAlertSecondButtonReturn)[self website:nil];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)a {return YES;}
- (void)applicationWillTerminate:(NSNotification *)n {
    self.shuttingDown=YES;[self.timer invalidate];
    if(self.assertion)IOPMAssertionRelease(self.assertion);
    self.assertion=0;
    for(Tile *tile in self.cameras){tile.epoch++;[tile.player stop];}
}
- (void)windowDidResize:(NSNotification *)n { [self layout]; }
- (void)togglePin:(id)sender {
    self.pinOn=self.pin.state==NSControlStateValueOn;
    self.window.level=self.pinOn ? NSFloatingWindowLevel : NSNormalWindowLevel;
    [settings() setBool:self.pinOn forKey:@"pin"];
}
- (void)toggleLock:(id)sender {
    self.locked=self.lock.state==NSControlStateValueOn;
    NSRect before=self.window.frame;
    self.window.movable=!self.locked;
    if(self.locked)self.window.styleMask&=~NSWindowStyleMaskResizable;
    else self.window.styleMask|=NSWindowStyleMaskResizable;
    [self.window standardWindowButton:NSWindowZoomButton].enabled=!self.locked;
    [self.window setFrame:before display:YES];
    [settings() setBool:self.locked forKey:@"lock"];
}
- (void)toggleAwake:(id)sender {
    if(self.awake.state==NSControlStateValueOn){
        if(!self.assertion && IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep,kIOPMAssertionLevelOn,CFSTR("ONVIF Camera Wall · Keep Display Awake"),&_assertion)!=kIOReturnSuccess){
            self.assertion=0;self.awake.state=NSControlStateValueOff;
            if(![NSProcessInfo.processInfo.arguments containsObject:@"--ui-smoke"])alert(@"无法保持亮屏",@"macOS 没有接受亮屏请求。");
        }
    } else if(self.assertion) {IOPMAssertionRelease(self.assertion);self.assertion=0;}
}
- (void)layout {
    if(!self.tiles)return;
    NSRect b=self.window.contentView.bounds; CGFloat w=NSWidth(b),h=NSHeight(b);
    frame(self.bar,14,h-45,w-28,36);
    frame(self.tiles,14,34,w-28,MAX(h-94,1));
    frame(self.empty,20,h/2-25,w-40,44);self.empty.hidden=self.cameras.count!=0;
    frame(self.summary,16,8,MAX(w-132,80),18);frame(self.credit,w-96,8,88,18);
    self.add.enabled=self.cameras.count<maxCameras;
    NSUInteger n=self.cameras.count;
    if(!n){self.summary.stringValue=[Playback available]?@"播放引擎就绪 · 局域网连接":@"VLC 播放引擎未就绪 · 应用菜单 → 检查 VLC 播放引擎";return;}
    NSUInteger cols=n<2?1:(n<=4?2:(n<=9?3:4)),rows=(n+cols-1)/cols;
    CGFloat gap=8,tw=(NSWidth(self.tiles.bounds)-(cols-1)*gap)/cols,th=(NSHeight(self.tiles.bounds)-(rows-1)*gap)/rows;
    for(NSUInteger i=0;i<n;i++){
        frame(self.cameras[i],(i%cols)*(tw+gap),(rows-1-(i/cols))*(th+gap),MAX(tw,1),MAX(th,1));
    }
    self.summary.stringValue=[NSString stringWithFormat:@"%lu 路 · %lu × %lu · 默认静音",(unsigned long)n,(unsigned long)rows,(unsigned long)cols];
}
- (void)insertCamera:(NSMutableDictionary *)data {
    Tile *tile=[[Tile alloc]initWithFrame:NSZeroRect];tile.data=data;tile.title.stringValue=data[@"name"] ?: @"摄像头";
    tile.pause=button(@"Ⅱ",self,@selector(pauseTile:));tile.pause.toolTip=@"暂停或继续";
    tile.refresh=button(@"↻",self,@selector(refreshTile:));tile.refresh.toolTip=@"重连";
    tile.edit=button(@"✎",self,@selector(editTile:));tile.edit.toolTip=@"编辑";
    tile.remove=button(@"×",self,@selector(removeTile:));tile.remove.toolTip=@"移除";
    for(NSButton *b in @[tile.pause,tile.refresh,tile.edit,tile.remove]){b.controlSize=NSControlSizeSmall;[tile addSubview:b];}
    [self.cameras addObject:tile];[self.tiles addSubview:tile];[self layout];
}
- (void)save {
    NSMutableArray *records=[NSMutableArray new];
    for(Tile *tile in self.cameras)[records addObject:[tile.data copy]];
    [settings() setObject:records forKey:@"cameras"];
}
- (Tile *)tileFor:(id)sender { return (Tile *)[(NSView *)sender superview]; }
- (void)addCamera:(id)sender {if(self.cameras.count<maxCameras)[self form:nil];}
- (void)editTile:(id)sender {[self form:[self tileFor:sender]];}
- (void)refreshTile:(id)sender {Tile *t=[self tileFor:sender]; t.retries=0;t.paused=NO;t.pause.title=@"Ⅱ";[self start:t];}
- (void)refreshAll:(id)sender {for(Tile *t in self.cameras){t.retries=0;t.paused=NO;t.pause.title=@"Ⅱ";[self start:t];}}
- (void)pauseTile:(id)sender {
    Tile *t=[self tileFor:sender];t.paused=!t.paused;t.pause.title=t.paused?@"▶":@"Ⅱ";
    if(t.paused){t.epoch++;t.searching=NO;[t.player stop];t.state.stringValue=@"已暂停";}
    else {t.retries=0;[self start:t];}
}
- (void)removeTile:(id)sender {
    Tile *t=[self tileFor:sender];
    NSAlert *a=[NSAlert new];a.messageText=@"移除这台摄像头？";a.informativeText=t.title.stringValue;
    [a addButtonWithTitle:@"移除"];[a addButtonWithTitle:@"取消"];
    if([a runModal]!=NSAlertFirstButtonReturn)return;
    t.epoch++; [t.player stop];VaultRemove(t.data[@"id"]);[t removeFromSuperview];[self.cameras removeObject:t];[self save];[self layout];
}
- (void)form:(Tile *)tile {
    NSDictionary *previous=tile.data ?: @{};
    NSAlert *a=[NSAlert new];a.messageText=tile?@"编辑摄像头":@"添加摄像头";
    a.informativeText=@"ONVIF 地址可只填 IP（支持端口）；特殊设备可填完整服务地址。直接 RTSP 也可以；两个都填时，RTSP 是备用。账户填摄像头的 ONVIF/RTSP 用户，大多数机型需先在摄像头开启 ONVIF。";
    [a addButtonWithTitle:@"保存并连接"];[a addButtonWithTitle:@"取消"];
    NSView *v=[[NSView alloc]initWithFrame:NSMakeRect(0,0,510,198)];a.accessoryView=v;
    NSMutableArray<NSTextField *> *f=[NSMutableArray new];
    NSArray *titles=@[@"显示名称",@"ONVIF 地址",@"RTSP 地址",@"用户名",@"密码"];
    NSArray *values=@[previous[@"name"] ?: @"",previous[@"endpoint"] ?: @"",previous[@"rtsp"] ?: @"",previous[@"user"] ?: @"",tile ? VaultGet(previous[@"id"]) : @""];
    NSArray *samples=@[@"门口",@"http://192.168.1.20/onvif/device_service",@"rtsp://192.168.1.20:554/stream",@"选填",@"选填 · 存在钥匙串"];
    for(NSUInteger i=0;i<titles.count;i++){
        NSTextField *label=text(titles[i]);frame(label,0,169-33*i,91,22);[v addSubview:label];
        NSTextField *field=i==4 ? [NSSecureTextField new] : [NSTextField new];field.stringValue=values[i];field.placeholderString=samples[i];
        frame(field,100,169-33*i,408,24);[v addSubview:field];[f addObject:field];
        if(i)f[i-1].nextKeyView=field;
    }
    NSButton *pick=[NSButton checkboxWithTitle:@"重新选择 ONVIF 主码流 / 子码流" target:nil action:nil];
    pick.state=tile ? NSControlStateValueOff : NSControlStateValueOn;frame(pick,98,5,395,22);[v addSubview:pick];f[4].nextKeyView=pick;
    a.window.initialFirstResponder=f[0];
    if([a runModal]!=NSAlertFirstButtonReturn)return;
    NSString *name=[f[0].stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSString *endpoint=[f[1].stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSString *rtsp=[f[2].stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSString *user=f[3].stringValue,*pass=f[4].stringValue;
    NSURL *on=deviceAddress(endpoint),*direct=[ONVIF safeURL:rtsp protocols:@[@"rtsp",@"rtsps"]];
    if((endpoint.length && !on)||(rtsp.length && !direct)||(!on && !direct) || (pass.length && !user.length)){
        alert(@"检查输入",@"地址需使用 HTTP(S) 或 RTSP(S)，不要在地址内写用户名、密码或锚点。有密码时需填用户名。");
        dispatch_async(dispatch_get_main_queue(), ^{[self form:tile];});return;
    }
    if(on)endpoint=on.absoluteString;
    NSString *identifier=previous[@"id"] ?: NSUUID.UUID.UUIDString;
    if(!VaultPut(identifier,pass)){alert(@"无法写入钥匙串",@"密码没有存入配置。请确认本机登录钥匙串可用。");return;}
    NSString *token=((pick.state==NSControlStateValueOn) || ![endpoint isEqual:previous[@"endpoint"]]) ? @"" : (previous[@"token"] ?: @"");
    NSMutableDictionary *data=[@{@"id":identifier,@"name":name.length?name:(on.host ?: direct.host),@"endpoint":endpoint,@"rtsp":rtsp,@"user":user,@"token":token} mutableCopy];
    if(!tile){[self insertCamera:data];tile=self.cameras.lastObject;}
    else {tile.data=data;tile.title.stringValue=data[@"name"];}
    [self save];tile.paused=NO;tile.pause.title=@"Ⅱ";tile.retries=0;[self start:tile];
}
- (void)open:(NSURL *)url on:(Tile *)t password:(NSString *)password {
    t.searching=NO;t.since=NSDate.date;
    if(![t.player play:url username:t.data[@"user"] password:password]){
        t.state.stringValue=@"播放未启动";[self recover:t];
    }else t.state.stringValue=@"已请求播放…";
}
- (void)start:(Tile *)t {
    if(self.shuttingDown || t.paused)return;
    NSUInteger checked=++t.epoch;
    [t.player stop];t.searching=NO;t.since=NSDate.date;t.triedFallback=NO;
    if(![Playback available]){t.state.stringValue=@"VLC 未就绪";t.state.toolTip=[Playback diagnostic];t.paused=YES;t.pause.title=@"▶";return;}
    NSString *pass=VaultGet(t.data[@"id"]);
    NSURL *on=deviceAddress(t.data[@"endpoint"]);
    NSURL *fallback=[ONVIF safeURL:t.data[@"rtsp"] protocols:@[@"rtsp",@"rtsps"]];
    if(!on){
        if(fallback){t.triedFallback=YES;[self open:fallback on:t password:pass];}
        else {t.state.stringValue=@"没有有效地址";t.paused=YES;t.pause.title=@"▶";}
        return;
    }
    t.searching=YES;t.state.stringValue=@"查询 ONVIF 配置…";
    ONVIF *client=[[ONVIF alloc]initWithEndpoint:on user:t.data[@"user"] password:pass];
    void (^fail)(NSError *)=^(NSError *e){
        if(t.epoch!=checked || self.shuttingDown)return;
        t.searching=NO;t.state.toolTip=e.localizedDescription;
        if(fallback){t.triedFallback=YES;[self open:fallback on:t password:pass];}
        else {t.state.stringValue=@"ONVIF 连接失败";[self retry:t];}
    };
    [client profiles:^(NSArray *profiles,NSError *e){
        if(t.epoch!=checked || self.shuttingDown)return;
        if(!profiles.count){fail(e);return;}
        NSString *token=t.data[@"token"];BOOL found=NO;
        for(NSDictionary *p in profiles)if([p[@"token"] isEqual:token]){found=YES;break;}
        if(!found){
            if(profiles.count==1)token=profiles[0][@"token"];
            else {
                NSAlert *a=[NSAlert new];a.messageText=[NSString stringWithFormat:@"%@ · 选择码流",t.title.stringValue];
                a.informativeText=@"多路同看优先选分辨率较低的子码流。";
                [a addButtonWithTitle:@"连接"];[a addButtonWithTitle:@"取消"];
                NSPopUpButton *pop=[[NSPopUpButton alloc]initWithFrame:NSMakeRect(0,0,386,25) pullsDown:NO];
                NSUInteger i=0;
                for(NSDictionary *p in profiles){[pop addItemWithTitle:[NSString stringWithFormat:@"%lu. %@ · %@ × %@ · %@",(unsigned long)++i,p[@"name"] ?: p[@"token"],p[@"Width"] ?: @"?",p[@"Height"] ?: @"?",p[@"encoding"] ?: @"未知编码"]];}
                a.accessoryView=pop;
                if([a runModal]!=NSAlertFirstButtonReturn){t.searching=NO;t.paused=YES;t.pause.title=@"▶";t.state.stringValue=@"未选择码流";return;}
                token=profiles[(NSUInteger)pop.indexOfSelectedItem][@"token"];
            }
            if(t.epoch!=checked || self.shuttingDown)return;
            t.data[@"token"]=token;[self save];
        }
        [client streamFor:token reply:^(NSURL *url,NSError *error){
            if(t.epoch!=checked || self.shuttingDown)return;
            if(url)[self open:url on:t password:pass];else fail(error);
        }];
    }];
}
- (void)recover:(Tile *)t {
    NSURL *fallback=[ONVIF safeURL:t.data[@"rtsp"] protocols:@[@"rtsp",@"rtsps"]];
    if(!t.triedFallback && fallback){
        t.triedFallback=YES;[self open:fallback on:t password:VaultGet(t.data[@"id"])];
    }else [self retry:t];
}
- (void)retry:(Tile *)t {
    if(t.paused || self.shuttingDown)return;
    NSUInteger current=++t.epoch;t.searching=YES;
    NSUInteger attempt=t.retries;
    t.retries=MIN(attempt+1,12ul);
    NSUInteger secs=MIN(30ul,2ul << MIN(attempt,4ul));
    t.state.stringValue=[NSString stringWithFormat:@"%lu 秒后重连",(unsigned long)secs];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,(int64_t)(secs*NSEC_PER_SEC)),dispatch_get_main_queue(), ^{
        if(t.epoch==current && !self.shuttingDown && !t.paused)[self start:t];
    });
}
- (void)tick {
    for(Tile *t in self.cameras) {
        if(t.searching || t.paused || !t.since)continue;
        int state=[t.player state];
        if(state==3){
            t.state.stringValue=@"播放中"; t.retries=0; t.since=NSDate.date;
        } else if(state==5 || state==6 || state==7 || (state!=4 && -t.since.timeIntervalSinceNow>=12)){
            [t.player stop];[self recover:t];
        } else if(state>=0)t.state.stringValue=@"正在缓冲…";
    }
}
- (void)playSmoke {
    if(![Playback available]){fprintf(stderr,"VLC 3 arm64 engine not available\n");exit(4);}
    if(self.cameras.count){fprintf(stderr,"Smoke configuration should be empty\n");exit(5);}
    for(NSString *key in @[@"north",@"south"]){
        [self insertCamera:[@{@"id":[@"local-smoke-" stringByAppendingString:key],@"name":key,@"endpoint":@"",@"rtsp":[@"rtsp://127.0.0.1:18554/" stringByAppendingString:key],@"user":@""} mutableCopy]];
        [self start:self.cameras.lastObject];
    }
    __block int seconds=0, sustained=0;
    [NSTimer scheduledTimerWithTimeInterval:1 repeats:YES block:^(NSTimer *timer){
        Tile *a=self.cameras[0], *b=self.cameras[1];
        int n=[a.player state],s=[b.player state];
        printf("t=%d north=%d south=%d\n",++seconds,n,s);fflush(stdout);
        sustained=(n==3&&s==3)?sustained+1:0;
        if(sustained>=3 || seconds>=20){
            [timer invalidate];[self applicationWillTerminate:nil];exit(sustained>=3?0:6);
        }
    }];
}
#if WALL_CAPTURE
- (void)captureDemo {
    NSArray *argv=NSProcessInfo.processInfo.arguments;
    NSUInteger channels=[argv containsObject:@"--two"]?2:4;
    NSArray *labels=@[@"入口",@"车库",@"庭院",@"走廊"];
    if(self.cameras.count || argv.count<3)exit(9);
    [self.window setContentSize:NSMakeSize(1152,760)];
    for(NSUInteger i=0;i<channels;i++) {
        [self insertCamera:[@{@"id":[NSString stringWithFormat:@"demo-%lu",(unsigned long)i],@"name":labels[i]} mutableCopy]];
        Tile *t=self.cameras.lastObject;
        t.state.stringValue=@"演示画面";
        CaptureScene *scene=[[CaptureScene alloc] initWithFrame:t.video.bounds];
        scene.cameraIndex=i;scene.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;
        [t.video addSubview:scene];
    }
    [self layout];
    [self.window.contentView layoutSubtreeIfNeeded];
    [self.window displayIfNeeded];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,350*NSEC_PER_MSEC),dispatch_get_main_queue(), ^{
        NSView *v=self.window.contentView.superview ?: self.window.contentView;
        [v layoutSubtreeIfNeeded];
        NSBitmapImageRep *b=[v bitmapImageRepForCachingDisplayInRect:v.bounds];
        [v cacheDisplayInRect:v.bounds toBitmapImageRep:b];
        NSData *d=[b representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        if(!d || ![d writeToFile:argv.lastObject atomically:YES])exit(10);
        NSLog(@"Captured AppKit window %ld × %ld",(long)b.pixelsWide,(long)b.pixelsHigh);
        exit(0);
    });
}
#endif
- (void)uiSmoke {
    // Invoked only by the local/CI smoke harness (never opens a camera).
    BOOL priorPin=[settings() boolForKey:@"pin"],priorLock=[settings() boolForKey:@"lock"];
    self.pin.state=NSControlStateValueOn;[self togglePin:self.pin];
    BOOL pinPass=self.window.level==NSFloatingWindowLevel;
    self.lock.state=NSControlStateValueOn;[self toggleLock:self.lock];
    BOOL lockPass=!self.window.isMovable && !(self.window.styleMask & NSWindowStyleMaskResizable);
    self.lock.state=NSControlStateValueOff;[self toggleLock:self.lock];
    BOOL unlockPass=self.window.isMovable && (self.window.styleMask & NSWindowStyleMaskResizable);
    self.pin.state=priorPin ? NSControlStateValueOn : NSControlStateValueOff;[self togglePin:self.pin];
    self.lock.state=priorLock ? NSControlStateValueOn : NSControlStateValueOff;[self toggleLock:self.lock];
    self.awake.state=NSControlStateValueOn;[self toggleAwake:self.awake];
    BOOL awakePass=self.assertion!=0;
    self.awake.state=NSControlStateValueOff;[self toggleAwake:self.awake];
    BOOL releasePass=self.assertion==0;
    printf("window-pin=%d window-lock=%d window-unlock=%d awake=%d release=%d libvlc=%d\n",pinPass,lockPass,unlockPass,awakePass,releasePass,[Playback available]);
    fflush(stdout);exit(pinPass&&lockPass&&unlockPass&&awakePass&&releasePass ? 0 : 1);
}
@end
int main(int argc,const char **argv){
    @autoreleasepool {
        NSApplication *app=NSApplication.sharedApplication;
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) Wall *wall=[Wall new];app.delegate=wall;
        [app run];
    }
    return 0;
}
