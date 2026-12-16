#import <Foundation/Foundation.h>
NSString *VaultGet(NSString *identifier);
BOOL VaultPut(NSString *identifier, NSString *password);
void VaultRemove(NSString *identifier);
