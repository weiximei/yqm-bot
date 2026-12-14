// Package credential 打开本机设置的专用密钥，并创建用于 SQLite 凭据的加密器。
package credential

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
)

// Open 使用本机单独的私有密钥，SQLite 只保存经过认证的密文。
// create 为 true 时仅在缺失时创建密钥。权限或格式不符时拒绝使用。
//
//	codec, err := credential.Open(keyPath, true)
func Open(path string, create bool) (cipher.AEAD, error) {
	if create {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			key := make([]byte, 32)
			if _, err = rand.Read(key); err == nil {
				var encoded []byte
				encoded, err = sealKey(key)
				if err == nil {
					_, err = file.Write(encoded)
				}
			}
			clear(key)
			if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
				_ = os.Remove(path)
				return nil, err
			}
		} else if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil, errors.New("本机密钥权限不安全")
	}
	encoded, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return nil, err
	}
	defer clear(encoded)
	key, err := openKey(encoded, info.Mode())
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("本机密钥无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
