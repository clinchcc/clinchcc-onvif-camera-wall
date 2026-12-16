#import "Vault.h"
#import <Security/Security.h>
static NSDictionary *query(NSString *id_) {
    return @{(__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService:@"com.lvruan.onvif-wall",
        (__bridge id)kSecAttrAccount:id_};
}
NSString *VaultGet(NSString *identifier) {
    NSMutableDictionary *q=[query(identifier) mutableCopy];
    q[(__bridge id)kSecReturnData]=@YES;
    q[(__bridge id)kSecMatchLimit]=(__bridge id)kSecMatchLimitOne;
    CFTypeRef item=NULL;
    if(SecItemCopyMatching((__bridge CFDictionaryRef)q,&item)!=errSecSuccess)return @"";
    return [[NSString alloc] initWithData:CFBridgingRelease(item) encoding:NSUTF8StringEncoding] ?: @"";
}
BOOL VaultPut(NSString *identifier,NSString *password) {
    if(!password.length){VaultRemove(identifier);return YES;}
    NSDictionary *q=query(identifier);
    NSDictionary *value=@{(__bridge id)kSecValueData:[password dataUsingEncoding:NSUTF8StringEncoding]};
    OSStatus status=SecItemUpdate((__bridge CFDictionaryRef)q,(__bridge CFDictionaryRef)value);
    if(status==errSecItemNotFound){
        NSMutableDictionary *all=[q mutableCopy]; [all addEntriesFromDictionary:value];
        status=SecItemAdd((__bridge CFDictionaryRef)all,NULL);
    }
    return status==errSecSuccess;
}
void VaultRemove(NSString *identifier){SecItemDelete((__bridge CFDictionaryRef)query(identifier));}
