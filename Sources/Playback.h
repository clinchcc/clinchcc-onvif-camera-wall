#import <Cocoa/Cocoa.h>
@interface Playback : NSObject
+ (BOOL)available;
- (instancetype)initWithView:(NSView *)view;
- (BOOL)play:(NSURL *)url username:(NSString *)username password:(NSString *)password;
- (int)state;
- (void)stop;
@end
