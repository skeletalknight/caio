// Package seal is the connection between a phone and this computer that nobody on the way can read or change, not even the
// server that passes it on.
//
// It is the Noise protocol framework (noiseprotocol.org) with the pattern IK: the phone knows the public key of the computer
// beforehand, because it has come with the code that the phone has scanned from the screen, and the computer learns the one
// of the phone. Both sides then agree on fresh keys for AES-256-GCM, so what somebody has recorded stays secret even if a
// computer or a phone is lost later. The other end is internal/web/door/noise.js.
//
// The curve is P-256 and not the more usual X25519: a browser must be able to keep the key of the phone without letting
// anybody read it, and Safari (18, for one) loses keys for X25519 when it stores them.
package seal

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"sync"
	"time"

	"github.com/flynn/noise"

	"github.com/skeletalknight/caio/internal/config"
)

// version is the first byte a phone sends. Together with the prologue it makes sure that both sides speak the same protocol.
const version = 1

var (
	prologue = []byte("caio 1")
	suite    = noise.NewCipherSuite(p256{}, noise.CipherAESGCM, noise.HashSHA256)
)

const handshakeTime = 15 * time.Second

// p256 is what the framework has to know of the curve. Public keys are points in the long form, as browsers write them.
type p256 struct{}

func (p256) DHName() string { return "P256" }
func (p256) DHLen() int     { return 65 }

func (p256) GenerateKeypair(io.Reader) (noise.DHKey, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return noise.DHKey{}, err
	}
	return noise.DHKey{Private: k.Bytes(), Public: k.PublicKey().Bytes()}, nil
}

// DH refuses what is no point of the curve.
func (p256) DH(private, public []byte) ([]byte, error) {
	own, err := ecdh.P256().NewPrivateKey(private)
	if err != nil {
		return nil, err
	}
	other, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	return own.ECDH(other)
}

// Key is what this computer proves itself with.
type Key struct{ pair noise.DHKey }

// LoadKey reads the key from a file, or creates it.
func LoadKey(path string) (Key, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		k, err := NewKey()
		if err != nil {
			return k, err
		}
		return k, config.WriteFile(path, k.pair.Private)
	}
	if err != nil {
		return Key{}, err
	}
	k, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		return Key{}, fmt.Errorf("read %s: %w", path, err)
	}
	return Key{noise.DHKey{Private: raw, Public: k.PublicKey().Bytes()}}, nil
}

// NewKey makes up a key.
func NewKey() (Key, error) {
	pair, err := suite.GenerateKeypair(rand.Reader)
	return Key{pair}, err
}

// Public is the half of the key that the phone has to know.
func (k Key) Public() []byte { return k.pair.Public }

// Short is the same in 33 bytes, because it has to fit into a code for the camera. The phone works out the rest.
func (k Key) Short() []byte {
	return append([]byte{2 + k.pair.Public[64]&1}, k.pair.Public[1:33]...)
}

// Name is how the server tells computers apart. It says nothing about them, and a stranger cannot guess it.
func (k Key) Name() string {
	sum := sha256.Sum256(append([]byte("caio name "), k.Short()...))
	return hex.EncodeToString(sum[:10])
}

// Conn is a sealed connection. What is sent arrives whole, unchanged and in order, or not at all.
type Conn struct {
	Peer []byte // the public key of the other side

	raw      net.Conn
	first    []byte     // what Confirm has read
	mu       sync.Mutex // of what is sent
	out, in  *noise.CipherState
	from, to []byte
}

// MaxMessage is the longest message. A record has two bytes for its length.
const MaxMessage = 1<<16 - 1 - 16

// record is the limit for the other side as well: 65535 bytes.
func writeRecord(w io.Writer, record []byte) error {
	_, err := w.Write(append(binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(record)), uint16(len(record))), record...))
	return err
}

func readRecord(r io.Reader, buffer []byte) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	record := buffer[:binary.BigEndian.Uint16(size[:])]
	_, err := io.ReadFull(r, record)
	return record, err
}

// Accept answers a phone. Whether it is one of the user's is up to the caller, who finds its key in Peer, but not before
// Confirm: until then all this could be a repetition of what somebody has recorded.
func Accept(raw net.Conn, key Key) (*Conn, error) {
	_ = raw.SetDeadline(time.Now().Add(handshakeTime))
	h, err := noise.NewHandshakeState(noise.Config{CipherSuite: suite, Random: rand.Reader, Pattern: noise.HandshakeIK, Prologue: prologue, StaticKeypair: key.pair})
	if err != nil {
		return nil, err
	}
	c := &Conn{raw: raw, from: make([]byte, 1<<16), to: make([]byte, 0, 1<<16)}
	hello, err := readRecord(raw, c.from)
	if err != nil {
		return nil, err
	}
	if len(hello) == 0 || hello[0] != version {
		return nil, errors.New("the page speaks another version of the protocol")
	}
	if _, _, _, err := h.ReadMessage(nil, hello[1:]); err != nil {
		return nil, err
	}
	answer, in, out, err := h.WriteMessage(nil, nil)
	if err != nil {
		return nil, err
	}
	c.Peer, c.in, c.out = h.PeerStatic(), in, out
	if err := writeRecord(raw, answer); err != nil {
		return nil, err
	}
	return c, raw.SetDeadline(time.Time{})
}

// Confirm waits for the first message, which only the phone with the key in Peer can have sent, and now.
func (c *Conn) Confirm() error {
	_ = c.raw.SetReadDeadline(time.Now().Add(handshakeTime))
	message, err := c.Receive()
	if err != nil {
		return err
	}
	c.first = bytes.Clone(message)
	return c.raw.SetReadDeadline(time.Time{})
}

// Call is the side of the phone. caio uses it to see whether a phone could reach this computer.
func Call(raw net.Conn, own Key, peer []byte) (*Conn, error) {
	_ = raw.SetDeadline(time.Now().Add(handshakeTime))
	h, err := noise.NewHandshakeState(noise.Config{CipherSuite: suite, Random: rand.Reader, Pattern: noise.HandshakeIK, Initiator: true, Prologue: prologue, StaticKeypair: own.pair, PeerStatic: peer})
	if err != nil {
		return nil, err
	}
	hello, _, _, err := h.WriteMessage([]byte{version}, nil)
	if err != nil {
		return nil, err
	}
	if err := writeRecord(raw, hello); err != nil {
		return nil, err
	}
	c := &Conn{Peer: peer, raw: raw, from: make([]byte, 1<<16), to: make([]byte, 0, 1<<16)}
	answer, err := readRecord(raw, c.from)
	if err != nil {
		return nil, err
	}
	if _, c.out, c.in, err = h.ReadMessage(nil, answer); err != nil {
		return nil, err
	}
	return c, raw.SetDeadline(time.Time{})
}

// sendTime is how long one message may take. A phone that has gone must not hold on to what waits for it.
const sendTime = 30 * time.Second

// Send may be called by several at the same time.
func (c *Conn) Send(parts ...[]byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	message := c.to[:0]
	for _, p := range parts {
		message = append(message, p...)
	}
	if len(message) > MaxMessage {
		return errors.New("the message is too long")
	}
	record, err := c.out.Encrypt(nil, nil, message)
	if err != nil {
		return err
	}
	_ = c.raw.SetWriteDeadline(time.Now().Add(sendTime))
	if err := writeRecord(c.raw, record); err != nil {
		_ = c.raw.Close() // a part of it may have been sent, and nothing can follow
		return err
	}
	return nil
}

// Receive waits for the next message, which is valid until the next call. If anything is not as it was sent, the connection
// has ended.
func (c *Conn) Receive() ([]byte, error) {
	if first := c.first; first != nil {
		c.first = nil
		return first, nil
	}
	record, err := readRecord(c.raw, c.from)
	if err != nil {
		return nil, err
	}
	message, err := c.in.Decrypt(record[:0], nil, record)
	if err != nil {
		_ = c.raw.Close()
		return nil, err
	}
	return message, nil
}

// Close ends the connection.
func (c *Conn) Close() error { return c.raw.Close() }
