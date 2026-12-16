#import <Foundation/Foundation.h>
NS_ASSUME_NONNULL_BEGIN
typedef void (^ONVIFReply)(id _Nullable result, NSError * _Nullable error);
@interface ONVIF : NSObject <NSURLSessionTaskDelegate>
- (instancetype)initWithEndpoint:(NSURL *)endpoint user:(NSString *)username password:(NSString *)password;
- (void)profiles:(ONVIFReply)done;
- (void)streamFor:(NSString *)token reply:(ONVIFReply)done;
+ (nullable NSURL *)safeURL:(NSString *)input protocols:(NSArray<NSString *> *)protocols;
@end
NS_ASSUME_NONNULL_END
