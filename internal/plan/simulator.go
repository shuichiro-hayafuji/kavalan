package plan

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"time"
)

const simulatorHeader = "X-Kavalan-Simulator"

type simulatorKey struct{}
type simulator struct {
	code, key string
	attempts  int
	until     time.Time
}

func (s simulator) valid(key string) bool {
	return key != "" && s.key != "" && time.Now().Before(s.until) && subtle.ConstantTimeCompare([]byte(s.key), []byte(digest(key))) == 1
}

func (c *Connection) configureSimulator(browser string, issue bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if browser == "" || c.active == nil || c.active.browser != browser || !c.Welcomed {
		return "", errSession
	}
	c.active.sim = simulator{}
	if !issue {
		return "", nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%08d", n)
	c.active.sim = simulator{code: digest(code), attempts: 5, until: time.Now().Add(2 * time.Minute)}
	return code, nil
}

func (c *Connection) redeem(code string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active == nil || !c.Welcomed {
		return "", errSession
	}
	s := &c.active.sim
	if s.attempts <= 0 || !time.Now().Before(s.until) {
		return "", errSession
	}
	s.attempts--
	if subtle.ConstantTimeCompare([]byte(s.code), []byte(digest(code))) != 1 {
		return "", errSession
	}
	key := random()
	*s = simulator{key: digest(key), until: time.Now().Add(15 * time.Minute)}
	return key, nil
}
