// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/siemens/cshargextcap/iedauth"
)

// Security framework result codes (OSStatus), see SecBase.h.
const (
	errSecSuccess       = 0
	errSecDuplicateItem = -25299
	errSecItemNotFound  = -25300
)

const kCFStringEncodingUTF8 = 0x08000100

// secItemStore stores secrets as generic passwords in the user's login
// keychain, using the Security framework's SecItem API. The keychain items
// have the service “github.com/siemens/cshargextcap” and the store key as
// their account.
//
// The keychain may ask the user for allowing access to an item, such as after
// an update of the extcap plugin, until the user answers. The SecItem
// functions can't be cancelled, so the store methods run them on a separate
// goroutine, giving up waiting for them when their context gets done.
type secItemStore struct{}

var _ iedauth.Store = secItemStore{}

// New returns the user's login keychain as a store.
func New() iedauth.Store { return secItemStore{} }

// Get returns the secret stored under key.
func (secItemStore) Get(ctx context.Context, key string) ([]byte, error) {
	return await(ctx, func(sec *security) ([]byte, error) {
		scope := cfScope{sec: sec}
		defer scope.release()
		query := scope.dictionary(
			sec.kSecClass, sec.kSecClassGenericPassword,
			sec.kSecAttrService, scope.string(service),
			sec.kSecAttrAccount, scope.string(key),
			sec.kSecReturnData, sec.kCFBooleanTrue,
			sec.kSecMatchLimit, sec.kSecMatchLimitOne)
		var data uintptr
		switch status := sec.secItemCopyMatching(query, &data); status {
		case errSecSuccess:
			scope.keep(data)
		case errSecItemNotFound:
			return nil, iedauth.ErrNotFound
		default:
			return nil, sec.error(status)
		}
		return slices.Clone(unsafe.Slice(sec.cfDataGetBytePtr(data), sec.cfDataGetLength(data))), nil
	})
}

// Set stores secret under key, replacing any secret stored before.
func (secItemStore) Set(ctx context.Context, key string, secret []byte) error {
	_, err := await(ctx, func(sec *security) (struct{}, error) {
		scope := cfScope{sec: sec}
		defer scope.release()
		account, name, data := scope.string(key), scope.string(label(key)), scope.data(secret)
		status := sec.secItemAdd(scope.dictionary(
			sec.kSecClass, sec.kSecClassGenericPassword,
			sec.kSecAttrService, scope.string(service),
			sec.kSecAttrAccount, account,
			sec.kSecAttrLabel, name,
			sec.kSecValueData, data), nil)
		if status == errSecDuplicateItem {
			status = sec.secItemUpdate(
				scope.dictionary(
					sec.kSecClass, sec.kSecClassGenericPassword,
					sec.kSecAttrService, scope.string(service),
					sec.kSecAttrAccount, account),
				scope.dictionary(
					sec.kSecAttrLabel, name,
					sec.kSecValueData, data))
		}
		if status != errSecSuccess {
			return struct{}{}, sec.error(status)
		}
		return struct{}{}, nil
	})
	return err
}

// Delete removes the secret stored under key.
func (secItemStore) Delete(ctx context.Context, key string) error {
	_, err := await(ctx, func(sec *security) (struct{}, error) {
		scope := cfScope{sec: sec}
		defer scope.release()
		switch status := sec.secItemDelete(scope.dictionary(
			sec.kSecClass, sec.kSecClassGenericPassword,
			sec.kSecAttrService, scope.string(service),
			sec.kSecAttrAccount, scope.string(key))); status {
		case errSecSuccess, errSecItemNotFound:
			return struct{}{}, nil
		default:
			return struct{}{}, sec.error(status)
		}
	})
	return err
}

// await runs fn with the Security framework on a separate goroutine, giving up
// waiting for fn when ctx gets done. fn then keeps running in the background,
// such as while the keychain asks the user, until the user answers or this
// process ends.
func await[T any](ctx context.Context, fn func(sec *security) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	sec, err := loadSecurity()
	if err != nil {
		return zero, err
	}
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := fn(sec)
		done <- result{value: value, err: err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// security has the functions and constants of the CoreFoundation and Security
// frameworks for accessing the keychain. CoreFoundation objects, such as
// CFStringRef, are passed as uintptr.
type security struct {
	cfRelease                 func(obj uintptr)
	cfStringCreateWithCString func(alloc uintptr, str string, encoding uint32) uintptr
	cfStringGetCString        func(str uintptr, buf []byte, size int, encoding uint32) bool
	cfDataCreate              func(alloc uintptr, bytes []byte, length int) uintptr
	cfDataGetLength           func(data uintptr) int
	cfDataGetBytePtr          func(data uintptr) *byte
	cfDictionaryCreate        func(alloc uintptr, keys, values []uintptr, count int, keyCallBacks, valueCallBacks uintptr) uintptr

	secItemCopyMatching       func(query uintptr, result *uintptr) int32
	secItemAdd                func(attributes uintptr, result *uintptr) int32
	secItemUpdate             func(query, attributesToUpdate uintptr) int32
	secItemDelete             func(query uintptr) int32
	secCopyErrorMessageString func(status int32, reserved uintptr) uintptr

	// Addresses of the CFDictionary callbacks retaining and releasing
	// CoreFoundation keys and values.
	keyCallBacks, valueCallBacks uintptr

	kCFBooleanTrue           uintptr
	kSecClass                uintptr
	kSecClassGenericPassword uintptr
	kSecAttrService          uintptr
	kSecAttrAccount          uintptr
	kSecAttrLabel            uintptr
	kSecValueData            uintptr
	kSecReturnData           uintptr
	kSecMatchLimit           uintptr
	kSecMatchLimitOne        uintptr
}

// loadSecurity loads the CoreFoundation and Security frameworks, once.
var loadSecurity = sync.OnceValues(func() (*security, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nil, fmt.Errorf("cannot load CoreFoundation: %w", err)
	}
	secfw, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nil, fmt.Errorf("cannot load Security framework: %w", err)
	}
	sec := &security{}
	purego.RegisterLibFunc(&sec.cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&sec.cfStringCreateWithCString, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&sec.cfStringGetCString, cf, "CFStringGetCString")
	purego.RegisterLibFunc(&sec.cfDataCreate, cf, "CFDataCreate")
	purego.RegisterLibFunc(&sec.cfDataGetLength, cf, "CFDataGetLength")
	purego.RegisterLibFunc(&sec.cfDataGetBytePtr, cf, "CFDataGetBytePtr")
	purego.RegisterLibFunc(&sec.cfDictionaryCreate, cf, "CFDictionaryCreate")
	purego.RegisterLibFunc(&sec.secItemCopyMatching, secfw, "SecItemCopyMatching")
	purego.RegisterLibFunc(&sec.secItemAdd, secfw, "SecItemAdd")
	purego.RegisterLibFunc(&sec.secItemUpdate, secfw, "SecItemUpdate")
	purego.RegisterLibFunc(&sec.secItemDelete, secfw, "SecItemDelete")
	purego.RegisterLibFunc(&sec.secCopyErrorMessageString, secfw, "SecCopyErrorMessageString")

	for _, sym := range []struct {
		lib  uintptr
		name string
		addr *uintptr
		// deref the symbol's address to get the constant stored there,
		// instead of the address itself.
		deref bool
	}{
		{cf, "kCFTypeDictionaryKeyCallBacks", &sec.keyCallBacks, false},
		{cf, "kCFTypeDictionaryValueCallBacks", &sec.valueCallBacks, false},
		{cf, "kCFBooleanTrue", &sec.kCFBooleanTrue, true},
		{secfw, "kSecClass", &sec.kSecClass, true},
		{secfw, "kSecClassGenericPassword", &sec.kSecClassGenericPassword, true},
		{secfw, "kSecAttrService", &sec.kSecAttrService, true},
		{secfw, "kSecAttrAccount", &sec.kSecAttrAccount, true},
		{secfw, "kSecAttrLabel", &sec.kSecAttrLabel, true},
		{secfw, "kSecValueData", &sec.kSecValueData, true},
		{secfw, "kSecReturnData", &sec.kSecReturnData, true},
		{secfw, "kSecMatchLimit", &sec.kSecMatchLimit, true},
		{secfw, "kSecMatchLimitOne", &sec.kSecMatchLimitOne, true},
	} {
		addr, err := purego.Dlsym(sym.lib, sym.name)
		if err != nil {
			return nil, fmt.Errorf("cannot find %s: %w", sym.name, err)
		}
		if sym.deref {
			// Converting a pointer to addr instead of addr itself keeps go
			// vet from reporting a possible misuse of unsafe.Pointer.
			addr = **(**uintptr)(unsafe.Pointer(&addr))
		}
		*sym.addr = addr
	}
	return sec, nil
})

// error returns an error for status with the Security framework's
// description.
func (sec *security) error(status int32) error {
	msg := sec.secCopyErrorMessageString(status, 0)
	if msg == 0 {
		return fmt.Errorf("keychain error %d", status)
	}
	defer sec.cfRelease(msg)
	buf := make([]byte, 256)
	if !sec.cfStringGetCString(msg, buf, len(buf), kCFStringEncodingUTF8) {
		return fmt.Errorf("keychain error %d", status)
	}
	text, _, _ := bytes.Cut(buf, []byte{0})
	return fmt.Errorf("keychain error %d: %s", status, text)
}

// cfScope creates CoreFoundation objects, releasing them all together at the
// end of the scope.
type cfScope struct {
	sec  *security
	objs []uintptr
}

// keep releases obj at the end of the scope, and returns obj.
func (s *cfScope) keep(obj uintptr) uintptr {
	if obj != 0 {
		s.objs = append(s.objs, obj)
	}
	return obj
}

// release releases all objects of the scope.
func (s *cfScope) release() {
	for _, obj := range s.objs {
		s.sec.cfRelease(obj)
	}
	s.objs = nil
}

// string returns a new CFString with the contents of str.
func (s *cfScope) string(str string) uintptr {
	return s.keep(s.sec.cfStringCreateWithCString(0, str, kCFStringEncodingUTF8))
}

// data returns a new CFData with a copy of b.
func (s *cfScope) data(b []byte) uintptr {
	return s.keep(s.sec.cfDataCreate(0, b, len(b)))
}

// dictionary returns a new CFDictionary with the specified key and value
// pairs.
func (s *cfScope) dictionary(keysAndValues ...uintptr) uintptr {
	var keys, values []uintptr
	for pair := range slices.Chunk(keysAndValues, 2) {
		keys = append(keys, pair[0])
		values = append(values, pair[1])
	}
	return s.keep(s.sec.cfDictionaryCreate(0, keys, values, len(keys),
		s.sec.keyCallBacks, s.sec.valueCallBacks))
}
