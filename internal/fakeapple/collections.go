// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import "net/http"

/*
The fake has no fixtures for apps, packages, users, user groups, organizational units or audit events. Their collections always read as empty, which is enough for tests of what a data source does around the list (identifiers, argument handling) rather than with its contents.
*/
func (s *Server) emptyCollectionRoutes() []route {
	var routes []route
	for _, path := range []string{"apps", "packages", "users", "userGroups", "organizationalUnits", "auditEvents"} {
		routes = append(routes, route{pattern: "GET /v1/" + path, handler: s.emptyCollection})
	}
	return routes
}

func (s *Server) emptyCollection(w http.ResponseWriter, r *http.Request) {
	_, _, meta, links, ok := s.paginate(w, r, 0)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": []any{}, "links": links, "meta": meta})
}
