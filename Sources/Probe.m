#import <Foundation/Foundation.h>
#import "ONVIF.h"
#include <string.h>
// Fixture runner intentionally refuses non-loopback input; it logs no credentials.
int main(int argc,const char **argv){
    @autoreleasepool {
        NSString *endpoint=@"http://127.0.0.1:18080/onvif/device_service";
        NSURL *url=[ONVIF safeURL:endpoint protocols:@[@"http"]];
        BOOL authenticated=argc>1 && strcmp(argv[1],"--auth")==0;
        ONVIF *client=[[ONVIF alloc] initWithEndpoint:url user:authenticated?@"demo":@"" password:authenticated?@"mock-demo":@""];
        [client profiles:^(NSArray *profiles,NSError *err){
            if(profiles.count!=2){fprintf(stderr,"Expected 2 profiles. %s\n",err.localizedDescription.UTF8String ?: "");exit(2);}
            NSArray *paths=@[@"/north",@"/south"];
            NSMutableArray *matched=[@[@NO,@NO] mutableCopy];
            __block NSUInteger pending=2;
            for(NSUInteger i=0;i<profiles.count;i++){
                [client streamFor:profiles[i][@"token"] reply:^(NSURL *uri,NSError *e){
                    matched[i]=@([uri.host isEqual:@"127.0.0.1"] && [uri.path isEqual:paths[i]] && uri.port.integerValue==18554);
                    if(--pending==0){
                        printf("SOAP Media 1: north=%d south=%d\n",[matched[0] boolValue],[matched[1] boolValue]);
                        exit([matched[0] boolValue]&&[matched[1] boolValue]?0:3);
                    }
                }];
            }
        }];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW,27*NSEC_PER_SEC),dispatch_get_main_queue(), ^{fprintf(stderr,"Probe timed out\n");exit(4);});
        dispatch_main();
    }
}
