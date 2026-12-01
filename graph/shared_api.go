package graph

import (
	"net/http"

	"github.com/withholm/dolly-cli/graph/api"
	"github.com/withholm/dolly-cli/shared"
)

// The server is an API of the shared router (see package shared).
var _ shared.API = (*Server)(nil)

// Name is the name of the API: graph.
func (s *Server) Name() string { return "graph" }

// Prefixes are the path starts that the Graph API answers. The second is the receiver of change notifications (subscriptions.go), and the third is where
// the download addresses of files are (@microsoft.graph.downloadUrl, see drive_download.go). The fourth is the SCIM target (sync.go).
func (s *Server) Prefixes() []string {
	return []string{BasePath + "/", ReceiverPath, api.DownloadPrefix, ScimPath + "/"}
}

// Owns says that the images of the branding are ours. Their path starts with the tenant (/{tenant}/logintenantbranding/{locale}/{name}), so it is not a prefix.
func (s *Server) Owns(r *http.Request) bool {
	return r.Method == http.MethodGet && api.IsCDNPath(r.URL.Path)
}
