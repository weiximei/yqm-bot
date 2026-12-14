//go:build !windows

package credential

import "os"

// sealKey 在类 Unix 下复用调用方创建的 0600 私有密钥文件。
func sealKey(key []byte) ([]byte, error) { return key, nil }

// openKey 仅接受本机用户专用的密钥文件，拒绝组或其他用户可访问的文件。
func openKey(key []byte, mode os.FileMode) ([]byte, error) {
	if mode.Perm()&0077 != 0 {
		return nil, os.ErrPermission
	}
	return key, nil
}
