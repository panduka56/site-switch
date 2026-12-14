package main

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation -framework SystemConfiguration
#cgo CFLAGS: -Wno-deprecated-declarations
#include <Security/Security.h>
#include <SystemConfiguration/SystemConfiguration.h>
#include <stdlib.h>
#include <string.h>

static int systemProxy(void) {
 CFDictionaryRef p=SCDynamicStoreCopyProxies(NULL);
 if(!p) return 1;
 CFStringRef keys[]={kSCPropNetProxiesHTTPEnable,kSCPropNetProxiesHTTPSEnable,kSCPropNetProxiesSOCKSEnable,kSCPropNetProxiesProxyAutoConfigEnable,kSCPropNetProxiesProxyAutoDiscoveryEnable};
 int enabled=0;
 for(int i=0;i<5;i++){
  CFNumberRef n=CFDictionaryGetValue(p,keys[i]);
  int value=0;
  if(n && CFGetTypeID(n)==CFNumberGetTypeID() && CFNumberGetValue(n,kCFNumberIntType,&value)) enabled |= value;
 }
 CFRelease(p);
 return enabled;
}

// Keys are never passed in command line arguments or environment variables.
static int item(const char *service,const char *account,int operation,char *value,int length) {
 SecKeychainItemRef ref=NULL;
 UInt32 n=0;
 void *buf=NULL;
 OSStatus result=SecKeychainFindGenericPassword(NULL,strlen(service),service,strlen(account),account,
    operation==1 ? &n:NULL,operation==1 ? &buf:NULL,&ref);
 if(result==errSecItemNotFound && operation==2){
  return SecKeychainAddGenericPassword(NULL,strlen(service),service,strlen(account),account,length,value,NULL);
 }
 if(result!=errSecSuccess)return result;
 if(operation==1){
   if(n>0 && n<=length){memcpy(value,buf,n);result=(int)n;}else result=-1;
   if(buf)SecKeychainItemFreeContent(NULL,buf);
 }else if(operation==2){
   result=SecKeychainItemModifyAttributesAndData(ref,NULL,length,value);
 }else if(operation==3){
   result=SecKeychainItemDelete(ref);
 }
 if(ref)CFRelease(ref);
 return result;
}
*/
import "C"
import (
	"errors"
	"unsafe"
)

const service = "Site Switch • WireGuard"

func vault(name, account string, op int, data []byte) (string, error) {
	s, a := C.CString(name), C.CString(account)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	if op == 1 {
		data = make([]byte, 32768)
		defer clear(data)
	}
	var ptr *C.char
	if len(data) > 0 {
		ptr = (*C.char)(unsafe.Pointer(&data[0]))
	}
	result := int(C.item(s, a, C.int(op), ptr, C.int(len(data))))
	if op == 1 && result > 0 {
		return string(data[:result]), nil
	}
	if result == int(C.errSecItemNotFound) {
		return "", nil
	}
	if result != 0 {
		return "", errors.New("Keychain access failed. Unlock your login keychain and try again.")
	}
	return "ok", nil
}

func hasSystemProxy() bool { return C.systemProxy() != 0 }
