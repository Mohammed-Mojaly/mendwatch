package health

import (
	"errors"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
)

// httpOptions asks a web server about itself; the user agent names the probe
// in access logs.
const httpOptions = "OPTIONS * HTTP/1.0\r\nUser-Agent: " + brand.Name + "-probe\r\n\r\n"

// webKinds answer HTTP on their TCP sockets.
var webKinds = map[string]bool{detector.KindNginx: true, detector.KindApache: true, detector.KindOLS: true}

// A connection being accepted proves only that the kernel listens on the
// socket: it does so for a frozen process, or one whose workers are all
// stuck, too. For the kinds below a probe also waits for the service itself
// to answer, without logging in or running anything. Any answer counts, even
// an error or a closed connection; only silence fails.
//
// HTTP servers are asked "OPTIONS *", which the server answers itself
// without reaching a site's application. It still writes a line to the access
// log, so while a web server answers it is asked at most once per HTTPEvery;
// once it falls silent it is asked on every check until it answers again.

// Docker is asked "GET /_ping" on its API socket only: the daemon answers it
// itself, and a frozen daemon leaves every docker command hanging while the
// socket still accepts connections.

// errNoAnswer is a probe that connected but heard nothing back.
var errNoAnswer = errors.New("connected, but no answer")

// fcgiGetValues is a FastCGI management record asking for FCGI_MPXS_CONNS.
// PHP-FPM answers it from a worker without running a script.
var fcgiGetValues = string([]byte{1, 9, 0, 0, 0, 17, 0, 0, 15, 0}) + "FCGI_MPXS_CONNS"

// question returns what to send to a service of kind on probe p, and whether
// to wait for an answer at all. An empty question waits for the service to
// speak first.
func question(kind string, p detector.Probe) (string, bool) {
	switch kind {
	case "redis":
		return "PING\r\n", p.Type == "unix" || port(p) == "6379"
	case "mysql":
		// The X protocol (33060, mysqlx.sock) waits for the client.
		return "", port(p) == "3306" || (p.Type == "unix" && !strings.Contains(path.Base(p.Address), "mysqlx"))
	case "memcached":
		return "version\r\n", port(p) == "11211"
	case "php-fpm":
		return fcgiGetValues, true
	case detector.KindDocker:
		return "GET /_ping HTTP/1.0\r\nUser-Agent: " + brand.Name + "-probe\r\n\r\n", p.Type == "unix" && path.Base(p.Address) == "docker.sock"
	}
	if webKinds[kind] {
		return httpOptions, p.Type == "tcp"
	}
	return "", false
}

func port(p detector.Probe) string {
	if p.Type != "tcp" {
		return ""
	}
	_, port, _ := net.SplitHostPort(p.Address)
	return port
}

// awaitAnswer sends q on conn and waits until timeout for one byte back.
func awaitAnswer(conn net.Conn, q string, timeout time.Duration) error {
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if q != "" {
		if _, err := conn.Write([]byte(q)); err != nil {
			return answered(err)
		}
	}
	var b [1]byte
	_, err := conn.Read(b[:])
	return answered(err)
}

// answered keeps only silence as a failure.
func answered(err error) error {
	if err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
		return errNoAnswer
	}
	return nil
}
