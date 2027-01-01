package dashboard

import "net/http"

// SetForward sets what answers instead of this server while another
// replica leads: next returns nil while this one should answer. Call it
// before Open.
func (s *Server) SetForward(next func() http.Handler) { s.forward = next }

// forwarding is the listener's handler: the primary's answer on a
// standby, this server's otherwise.
func (s *Server) forwarding(own http.Handler) http.Handler {
	if s.forward == nil {
		return own
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if next := s.forward(); next != nil {
			next.ServeHTTP(w, r)
			return
		}
		own.ServeHTTP(w, r)
	})
}

// Standbys are the replicas that wait to take over: Primary is the pod
// that leads, Configured how many the chart runs and Synced how many
// have everything on disk now. Zones are the zones the replicas run in
// and Warning the line said when a zone outage stops kwatch; both are
// empty until the leader has looked.
type Standbys struct {
	Primary    string   `json:"primary"`
	Configured int      `json:"configured"`
	Synced     int      `json:"synced"`
	Zones      []string `json:"zones,omitempty"`
	Warning    string   `json:"warning,omitempty"`
}

// SetStandbys sets where the standbys stand. Call it before Open; an
// installation without standbys never does.
func (s *Server) SetStandbys(src func() Standbys) { s.standbySource = src }

// standbys is the standby part of /api/status; nil without standbys.
func (s *Server) standbys() *Standbys {
	if s.standbySource == nil {
		return nil
	}
	out := s.standbySource()
	return &out
}
