package web

import (
	"crypto/tls"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// quiet leaves out what every scanner on the internet causes, which would fill the disk in the end.
type quiet struct{}

func (quiet) Write(line []byte) (int, error) {
	if strings.Contains(string(line), "TLS handshake error") {
		return len(line), nil
	}
	return os.Stderr.Write(line)
}

// certificate reads the files again when they change, because certificates are renewed often.
func certificate(cert, key string) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var mu sync.Mutex
	var loaded *tls.Certificate
	var at, checked time.Time
	said := "" // the last problem
	return func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if loaded != nil && time.Since(checked) < time.Minute {
			return loaded, nil
		}
		checked = time.Now()
		info, err := os.Stat(cert)
		if err == nil && (loaded == nil || !info.ModTime().Equal(at)) {
			var pair tls.Certificate
			if pair, err = tls.LoadX509KeyPair(cert, key); err == nil {
				loaded, at = &pair, info.ModTime()
			}
		}
		if err != nil && err.Error() != said {
			said = err.Error()
			fmt.Println(time.Now().Format("01-02 15:04:05"), "certificate:", err)
		}
		if loaded == nil {
			return nil, err
		}
		return loaded, nil
	}
}
