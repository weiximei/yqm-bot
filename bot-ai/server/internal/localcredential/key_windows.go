//go:build windows

package credential

import (
	"os"
	"runtime"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sealKey 用 Windows DPAPI 当前账户保护密钥，即使复制文件也不能由其他账户解开。
func sealKey(key []byte) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(key)), Data: unsafe.SliceData(key)}
	var output windows.DataBlob
	err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	runtime.KeepAlive(key)
	return copyDPAPI(output), err
}

// openKey 使用当前用户的 DPAPI 解封，Windows 不依据合成的 Unix 权限位判断。
func openKey(value []byte, _ os.FileMode) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(value)), Data: unsafe.SliceData(value)}
	var output windows.DataBlob
	err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	runtime.KeepAlive(value)
	return copyDPAPI(output), err
}

// copyDPAPI 复制 Windows 分配的缓冲区并立即归还给系统。
func copyDPAPI(blob windows.DataBlob) []byte {
	if blob.Data == nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(blob.Data))))
	return slices.Clone(unsafe.Slice(blob.Data, blob.Size))
}
