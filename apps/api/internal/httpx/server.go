package httpx

import (
	"net"
	"net/http"
	"sync"
	"time"

	"myquiz/internal/config"
	"myquiz/internal/netsvc"
	"myquiz/internal/tlsauth"
)

// infoCacheTTL bounds how often interface/network state is recomputed, since
// the UI polls these endpoints and the values change rarely.
const infoCacheTTL = 3 * time.Second

type serverInfo struct {
	hostname string
	mdns     string
	ip       string
	ips      []string
	sharing  bool
}

// ServerHandler exposes local server information to the UI (connection screen,
// QR codes) so players can be pointed at the host's LAN address.
type ServerHandler struct {
	cfg config.Config

	mu       sync.Mutex
	cachedAt time.Time
	cached   serverInfo
}

// NewServerHandler builds a server handler.
func NewServerHandler(cfg config.Config) *ServerHandler {
	return &ServerHandler{cfg: cfg}
}

// info returns cached reachability data, recomputing it at most every
// infoCacheTTL.
func (h *ServerHandler) info() serverInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.cachedAt.IsZero() && time.Since(h.cachedAt) < infoCacheTTL {
		return h.cached
	}
	h.cached = serverInfo{
		hostname: netsvc.Hostname(),
		mdns:     netsvc.MDNSName(),
		ip:       netsvc.PrimaryIPv4(),
		ips:      netsvc.AllIPv4(),
		sharing:  netsvc.SharingActive(),
	}
	h.cachedAt = time.Now()
	return h.cached
}

// Connection handles GET /api/v1/server/connection.
func (h *ServerHandler) Connection(w http.ResponseWriter, r *http.Request) {
	info := h.info()
	port := h.cfg.Port

	scheme := "http"
	if h.cfg.HTTPS {
		scheme = "https"
	}

	origins := []string{}
	if info.ip != "" {
		origins = append(origins, scheme+"://"+net.JoinHostPort(info.ip, port))
	}
	if info.mdns != "" {
		origins = append(origins, scheme+"://"+net.JoinHostPort(info.mdns, port))
	}

	JSON(w, http.StatusOK, map[string]any{
		"hostname": info.hostname,
		"mdns":     info.mdns,
		"ip":       info.ip,
		"port":     port,
		"scheme":   scheme,
		"origins":  origins,
	})
}

// Network handles GET /api/v1/server/network — detected reachability modes.
func (h *ServerHandler) Network(w http.ResponseWriter, r *http.Request) {
	info := h.info()
	JSON(w, http.StatusOK, map[string]any{
		"sharing_active": info.sharing,
		"ips":            info.ips,
		"mdns":           info.mdns,
		"https":          h.cfg.HTTPS,
	})
}

// CA serves the local CA certificate so players can trust it (GET /ca.crt).
func (h *ServerHandler) CA(w http.ResponseWriter, r *http.Request) {
	if !tlsauth.WriteCA(w) {
		http.NotFound(w, r)
	}
}
