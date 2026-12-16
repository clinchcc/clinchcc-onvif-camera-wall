#import "Playback.h"
#include <dlfcn.h>
#include <stdbool.h>
#include <string.h>
#include <stdlib.h>
typedef struct {
    void *(*instanceNew)(int, const char * const *);
    const char *(*version)(void);
    void (*quiet)(void *);
    void *(*mediaNew)(void *,const char *);
    void (*mediaOption)(void *,const char *);
    void (*mediaRelease)(void *);
    void *(*playerNew)(void *);
    void (*playerMedia)(void *,void *);
    void (*playerView)(void *,void *);
    int (*playerPlay)(void *);
    void (*playerStop)(void *);
    void (*playerRelease)(void *);
    int (*playerState)(void *);
} VTable;
static VTable lib;
static void *instance;
static BOOL load(void) {
    if(instance)return YES;
    NSArray *roots=@[@"/Applications/VLC.app"];
    for(NSString *root in roots) {
        NSString *base=[root stringByAppendingPathComponent:@"Contents/MacOS"];
        for(NSString *name in @[@"lib/libvlc.dylib",@"lib/libvlc.5.dylib"]) {
            void *handle=dlopen([[base stringByAppendingPathComponent:name] fileSystemRepresentation],RTLD_NOW|RTLD_LOCAL);
            if(!handle)continue;
            lib.version=dlsym(handle,"libvlc_get_version");
            if(!lib.version || strncmp(lib.version(),"3.",2)){dlclose(handle);continue;}
#define GET(f, s) lib.f=dlsym(handle,s)
            GET(instanceNew,"libvlc_new"); GET(quiet,"libvlc_log_unset");
            GET(mediaNew,"libvlc_media_new_location"); GET(mediaOption,"libvlc_media_add_option");
            GET(mediaRelease,"libvlc_media_release"); GET(playerNew,"libvlc_media_player_new");
            GET(playerMedia,"libvlc_media_player_set_media");GET(playerView,"libvlc_media_player_set_nsobject");
            GET(playerPlay,"libvlc_media_player_play"); GET(playerStop,"libvlc_media_player_stop");
            GET(playerRelease,"libvlc_media_player_release"); GET(playerState,"libvlc_media_player_get_state");
#undef GET
            if(!(lib.instanceNew && lib.quiet && lib.mediaNew && lib.mediaOption && lib.mediaRelease && lib.playerNew && lib.playerMedia && lib.playerView && lib.playerPlay && lib.playerStop && lib.playerRelease && lib.playerState)){dlclose(handle);continue;}
            setenv("VLC_PLUGIN_PATH",[[base stringByAppendingPathComponent:@"plugins"] fileSystemRepresentation],1);
            const char *argv[]={"--quiet","--no-video-title-show","--no-audio","--no-video-deco","--no-disable-screensaver","--vout=macosx","--rtsp-tcp","--network-caching=400","--no-osd"};
            instance=lib.instanceNew(sizeof argv/sizeof argv[0],argv);
            if(instance){lib.quiet(instance);return YES;}
            dlclose(handle);
        }
    }
    return NO;
}
@interface Playback()
@property(nonatomic,strong) NSView *view;
@property(nonatomic,strong) NSView *surface;
@property(nonatomic) void *player;
@end
@implementation Playback
+ (BOOL)available { return load(); }
- (instancetype)initWithView:(NSView *)view { if((self=[super init]))_view=view; return self; }
- (BOOL)play:(NSURL *)url username:(NSString *)user password:(NSString *)password {
    [self stop];
    if(!load())return NO;
    NSURLComponents *parts=[NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:NO];
    if(user.length){parts.user=user;parts.password=password;}
    void *media=parts.URL ? lib.mediaNew(instance,parts.URL.absoluteString.UTF8String) : NULL;
    if(!media)return NO;
    self.player=lib.playerNew(instance);
    if(!self.player){lib.mediaRelease(media);return NO;}
    // Each session gets its own drawable. Old callbacks cannot change the new session.
    self.surface=[[NSView alloc] initWithFrame:self.view.bounds];
    self.surface.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable;
    [self.view addSubview:self.surface];
    lib.playerView(self.player,(__bridge void*)self.surface);
    lib.playerMedia(self.player,media);
    lib.mediaRelease(media);
    if(lib.playerPlay(self.player)!=0){[self stop];return NO;}
    return YES;
}
- (int)state {return self.player ? lib.playerState(self.player) : -1;}
- (void)stop {
    if(!self.player)return;
    // VLC 3 stop blocks. Detach video and stop on a private queue; never
    // let a broken camera freeze AppKit's event loop during teardown.
    void *p=self.player; self.player=NULL;
    NSView *retainedView=self.surface; self.surface=nil;
    [retainedView removeFromSuperview];
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED,0), ^{
        lib.playerStop(p); lib.playerView(p,NULL); lib.playerRelease(p);
        dispatch_async(dispatch_get_main_queue(), ^{ (void)retainedView; });
    });
}
- (void)dealloc { [self stop]; }
@end
