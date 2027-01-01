package web

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/config"
)

// Notifications go through the push service of the browser maker, which on an iPhone is Apple. It delivers them also while
// the app is closed, and cannot read them: the content is encrypted for the phone (RFC 8291), and the sender signs with a
// key of its own (RFC 8292).

// subscription is what a browser returns when the user allows notifications.
type subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

var b64 = base64.RawURLEncoding

func (s subscription) check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" && u.Hostname() != "127.0.0.1" || u.Host == "" {
		return errors.New("bad push address")
	}
	if _, err := s.public(); err != nil {
		return err
	}
	if auth, err := b64.DecodeString(strings.TrimRight(s.Keys.Auth, "=")); err != nil || len(auth) != 16 {
		return errors.New("bad push secret")
	}
	return nil
}

func (s subscription) public() (*ecdh.PublicKey, error) {
	raw, err := b64.DecodeString(strings.TrimRight(s.Keys.P256dh, "="))
	if err != nil {
		return nil, err
	}
	return ecdh.P256().NewPublicKey(raw)
}

type pusher struct {
	key    *ecdsa.PrivateKey
	public string // as browsers want it
	about  string // how the push service can reach the sender
	client http.Client
}

// newPusher loads the key that all subscriptions are bound to, or creates it.
func newPusher(about string) (*pusher, error) {
	path := filepath.Join(dir(), "push.key")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		if raw, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
			return nil, err
		}
		if err := config.WriteFile(path, raw); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("read %s: wrong kind of key", path)
	}
	public, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	if about == "" {
		about = "https://github.com" // the service only wants to see an address; the software has none of its own yet
	}
	return &pusher{key: key, public: b64.EncodeToString(public.Bytes()), about: about, client: http.Client{Timeout: 20 * time.Second}}, nil
}

var errUnsubscribed = errors.New("the device no longer accepts notifications")

// send delivers a message. topic replaces an earlier message with the same one that has not been delivered yet.
func (p *pusher) send(s subscription, content []byte, topic string) error {
	body, err := encrypt(s, content)
	if err != nil {
		return err
	}
	token, err := p.token(s.Endpoint)
	if err != nil {
		return err
	}
	r, err := http.NewRequest("POST", s.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Encoding", "aes128gcm")
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("TTL", "3600") // nobody wants to be asked an hour later
	r.Header.Set("Urgency", "high")
	r.Header.Set("Authorization", "vapid t="+token+", k="+p.public)
	if topic != "" {
		r.Header.Set("Topic", topic)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound:
		return errUnsubscribed
	case resp.StatusCode >= 300:
		return fmt.Errorf("the push service answered %s", resp.Status)
	}
	return nil
}

// token is a JSON web token that says who sends.
func (p *pusher) token(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": time.Now().Add(12 * time.Hour).Unix(), "sub": p.about})
	if err != nil {
		return "", err
	}
	text := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, sum[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return text + "." + b64.EncodeToString(signature), nil
}

func encrypt(s subscription, content []byte) ([]byte, error) {
	own, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return encryptWith(s, content, own, salt)
}

// encryptWith is RFC 8291, with the content in a single record.
func encryptWith(s subscription, content []byte, own *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	theirs, err := s.public()
	if err != nil {
		return nil, err
	}
	auth, err := b64.DecodeString(strings.TrimRight(s.Keys.Auth, "="))
	if err != nil {
		return nil, err
	}
	shared, err := own.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	public := own.PublicKey().Bytes()
	secret, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(theirs.Bytes())+string(public), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	const record = 4096
	if len(content)+1+gcm.Overhead() > record {
		return nil, errors.New("the notification is too long")
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, record)
	out = append(out, byte(len(public)))
	out = append(out, public...)
	return gcm.Seal(out, nonce, append(append([]byte{}, content...), 2), nil), nil
}
