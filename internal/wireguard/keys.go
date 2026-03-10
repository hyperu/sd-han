// Package wireguard provides WireGuard key generation and tunnel management.
//
// This package handles:
// - Curve25519 key pair generation for WireGuard
// - Key format conversion (raw to base64)
// - Peer key management
package wireguard

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/curve25519"
)

// KeySize is the size of a Curve25519 key in bytes.
const KeySize = 32

// Key represents a WireGuard key (public or private).
type Key [KeySize]byte

// String returns the base64-encoded representation of the key.
func (k Key) String() string {
	return base64.StdEncoding.EncodeToString(k[:])
}

// Hex returns the hex-encoded representation of the key.
func (k Key) Hex() string {
	return fmt.Sprintf("%x", k[:])
}

// IsZero returns true if the key is all zeros.
func (k Key) IsZero() bool {
	for _, b := range k {
		if b != 0 {
			return false
		}
	}
	return true
}

// PublicKey derives the public key from a private key.
func (k Key) PublicKey() (Key, error) {
	var pub [KeySize]byte
	var priv [KeySize]byte
	copy(priv[:], k[:])
	curve25519.ScalarBaseMult(&pub, &priv)
	var result Key
	copy(result[:], pub[:])
	return result, nil
}

// GeneratePrivateKey generates a new random private key.
// The key is masked according to WireGuard specification:
// - Byte 0: & 248
// - Byte 31: & 127 | 64
func GeneratePrivateKey() (Key, error) {
	var key Key
	if _, err := rand.Read(key[:]); err != nil {
		return key, fmt.Errorf("failed to generate random key: %w", err)
	}

	// Apply WireGuard key masking
	key[0] &= 248
	key[31] &= 127
	key[31] |= 64

	return key, nil
}

// GenerateKeyPair generates a new private/public key pair.
func GenerateKeyPair() (private Key, public Key, err error) {
	private, err = GeneratePrivateKey()
	if err != nil {
		return
	}
	public, err = private.PublicKey()
	return
}

// ParseKey parses a base64-encoded key string.
func ParseKey(s string) (Key, error) {
	var key Key
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return key, fmt.Errorf("failed to decode key: %w", err)
	}
	if len(data) != KeySize {
		return key, fmt.Errorf("invalid key size: got %d, expected %d", len(data), KeySize)
	}
	copy(key[:], data)
	return key, nil
}

// KeyPair represents a WireGuard key pair.
type KeyPair struct {
	PrivateKey Key
	PublicKey  Key
}

// GenerateKeyPair creates a new random key pair.
func GenerateKeyPairEx() (*KeyPair, error) {
	private, public, err := GenerateKeyPair()
	if err != nil {
		return nil, err
	}
	return &KeyPair{
		PrivateKey: private,
		PublicKey:  public,
	}, nil
}

// KeyManager manages WireGuard keys for a node.
type KeyManager struct {
	keyDir   string
	keyPair  *KeyPair
}

// NewKeyManager creates a new key manager.
func NewKeyManager(keyDir string) *KeyManager {
	return &KeyManager{
		keyDir: keyDir,
	}
}

// LoadOrGenerate loads existing keys or generates new ones.
func (km *KeyManager) LoadOrGenerate() (*KeyPair, error) {
	privateKeyPath := filepath.Join(km.keyDir, "private.key")
	publicKeyPath := filepath.Join(km.keyDir, "public.key")

	// Try to load existing keys
	if _, err := os.Stat(privateKeyPath); err == nil {
		return km.loadKeys(privateKeyPath, publicKeyPath)
	}

	// Generate new keys
	keyPair, err := GenerateKeyPairEx()
	if err != nil {
		return nil, fmt.Errorf("failed to generate key pair: %w", err)
	}

	// Save keys to disk
	if err := km.saveKeys(privateKeyPath, publicKeyPath, keyPair); err != nil {
		return nil, err
	}

	km.keyPair = keyPair
	return keyPair, nil
}

// loadKeys loads existing keys from disk.
func (km *KeyManager) loadKeys(privatePath, publicPath string) (*KeyPair, error) {
	// Check private key file permissions
	if err := checkKeyFilePermissions(privatePath); err != nil {
		return nil, fmt.Errorf("insecure private key file: %w", err)
	}

	privateData, err := os.ReadFile(privatePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read private key: %w", err)
	}

	publicData, err := os.ReadFile(publicPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read public key: %w", err)
	}

	privateKey, err := ParseKey(string(privateData))
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}

	publicKey, err := ParseKey(string(publicData))
	if err != nil {
		return nil, fmt.Errorf("failed to parse public key: %w", err)
	}

	keyPair := &KeyPair{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	}
	km.keyPair = keyPair
	return keyPair, nil
}

// checkKeyFilePermissions verifies that the private key file has secure permissions.
func checkKeyFilePermissions(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	// Get file mode
	mode := info.Mode().Perm()

	// Private key should be readable only by owner (no group/other access)
	// Allow at most 0o600 (rw-------)
	if mode&0077 != 0 {
		return fmt.Errorf("file has insecure permissions %o (should be 0600 or stricter)", mode)
	}

	return nil
}

// saveKeys saves keys to disk with restricted permissions.
func (km *KeyManager) saveKeys(privatePath, publicPath string, keyPair *KeyPair) error {
	// Ensure directory exists
	if err := os.MkdirAll(km.keyDir, 0700); err != nil {
		return fmt.Errorf("failed to create key directory: %w", err)
	}

	// Save private key with restricted permissions
	if err := os.WriteFile(privatePath, []byte(keyPair.PrivateKey.String()), 0600); err != nil {
		return fmt.Errorf("failed to write private key: %w", err)
	}

	// Save public key with normal permissions
	if err := os.WriteFile(publicPath, []byte(keyPair.PublicKey.String()), 0644); err != nil {
		return fmt.Errorf("failed to write public key: %w", err)
	}

	return nil
}

// GetKeyPair returns the current key pair.
func (km *KeyManager) GetKeyPair() *KeyPair {
	return km.keyPair
}
