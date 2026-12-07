// Package secret encrypts small values with a key kept in a file apart from
// the database, so that a copy of the database alone reveals nothing.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

// KeySize is the size of the key file, in bytes.
const KeySize = 32

type Box struct{ aead cipher.AEAD }

// Load reads the key file. A missing file is reported with os.IsNotExist.
func Load(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("%s: a chave deve ter %d bytes", path, KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// Seal encrypts plain. purpose binds the result to one use.
func (b *Box) Seal(plain, purpose []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, purpose), nil
}

// ErrOpen means another key, another purpose or damaged data.
var ErrOpen = errors.New("não foi possível abrir o dado criptografado")

func (b *Box) Open(sealed, purpose []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n+b.aead.Overhead() {
		return nil, ErrOpen
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], purpose)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
