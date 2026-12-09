// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// familyDisplayNames maps the API's product family values to the names Apple uses in error details. Only AppleTV has been seen live (in the 409 for a family held by another server); the rest follow Apple's product naming.
var familyDisplayNames = map[string]string{
	"APPLE_TV": "AppleTV",
	"IPAD":     "iPad",
	"IPHONE":   "iPhone",
	"IPOD":     "iPod",
	"MAC":      "Mac",
	"VISION":   "Vision",
	"WATCH":    "Watch",
}

// mdmServerFields are the field names Apple accepts in fields[mdmServers]. deviceCount is documented but rejected (verified live).
var mdmServerFields = []string{"serverName", "serverType", "status", "enableMdmDisownFlag", "defaultProductFamilies", "lastConnectedDateTime", "lastConnectedIp", "createdDateTime", "updatedDateTime", "devices"}

// MdmServerState is the fake's view of an MDM server, for test assertions. CertificatePatches counts PATCH requests that carried serverCertificate, each of which resets the server's ADE token at Apple even when the certificate is unchanged.
type MdmServerState struct {
	Name               string
	Families           []string
	DisownFlag         bool
	CertificatePatches int
	Deleted            bool

	CertificateName string
	CertificateData string
}

type mdmServer struct {
	id      string
	created string
	updated string

	lastConnected   any
	lastConnectedIP any
	MdmServerState
}

type mdmServerCertificate struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type mdmServerAttributes struct {
	ServerName             *string               `json:"serverName"`
	ServerCertificate      *mdmServerCertificate `json:"serverCertificate"`
	DefaultProductFamilies *[]string             `json:"defaultProductFamilies"`
	EnableMdmDisownFlag    *bool                 `json:"enableMdmDisownFlag"`
}

type mdmServerRequest struct {
	Data struct {
		Type       string              `json:"type"`
		ID         string              `json:"id"`
		Attributes mdmServerAttributes `json:"attributes"`
	} `json:"data"`
}

func (s *Server) mdmServerRoutes() []route {
	return []route{
		{pattern: "GET /v1/mdmServers", handler: s.listMdmServers},
		{pattern: "POST /v1/mdmServers", handler: s.createMdmServer},
		{pattern: "GET /v1/mdmServers/{id}", handler: s.getMdmServer},
		{pattern: "PATCH /v1/mdmServers/{id}", handler: s.updateMdmServer},
		{pattern: "DELETE /v1/mdmServers/{id}", handler: s.deleteMdmServer},
		{pattern: "GET /v1/mdmServers/{id}/relationships/devices", handler: s.listMdmServerDeviceLinkages},
	}
}

// AddMdmServer creates an MDM server as if it had been made in the portal, with the given default product families, and returns its ID.
func (s *Server) AddMdmServer(name string, families ...string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range families {
		if _, ok := familyDisplayNames[f]; !ok {
			s.t.Fatalf("fakeapple: unknown product family %q", f)
		}
		if holder := s.familyHolder(f, ""); holder != "" {
			s.t.Fatalf("fakeapple: product family %s is already assigned to server %s", f, holder)
		}
	}
	return s.newMdmServer(name, families, true, mdmServerCertificate{}).id
}

// SetMdmServerLastConnected sets when and from where the server last connected, which Apple reports as lastConnectedDateTime and lastConnectedIp. A new server has never connected, so both are null until this is called.
func (s *Server) SetMdmServerLastConnected(id, dateTime, ip string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.mdmServers[id]
	if !ok {
		s.t.Fatalf("fakeapple: no MDM server %q", id)
	}
	m.lastConnected, m.lastConnectedIP = dateTime, ip
}

// MdmServer returns the state of the server with the given ID, including servers deleted through the API.
func (s *Server) MdmServer(id string) MdmServerState {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.mdmServers[id]
	if !ok {
		s.t.Fatalf("fakeapple: no MDM server %q", id)
	}
	st := m.MdmServerState
	st.Families = slices.Clone(st.Families)
	return st
}

// SetMdmServerDisownFlag changes a server's enableMdmDisownFlag as if done in the portal, outside Terraform.
func (s *Server) SetMdmServerDisownFlag(id string, disown bool) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.mdmServers[id]
	if !ok {
		s.t.Fatalf("fakeapple: no MDM server %q", id)
	}
	m.DisownFlag = disown
}

func (s *Server) newMdmServer(name string, families []string, disown bool, cert mdmServerCertificate) *mdmServer {
	ts := now()
	m := &mdmServer{
		id:      strings.ToUpper(randomHex(16)),
		created: ts,
		updated: ts,
		MdmServerState: MdmServerState{
			Name:            name,
			Families:        nilIfEmpty(families),
			DisownFlag:      disown,
			CertificateName: cert.Name,
			CertificateData: cert.Data,
		},
	}
	s.mdmServers[m.id] = m
	s.mdmServerOrder = append(s.mdmServerOrder, m.id)
	return m
}

// liveMdmServer returns the server with the given ID unless it does not exist or was deleted.
func (s *Server) liveMdmServer(id string) *mdmServer {
	m, ok := s.mdmServers[id]
	if !ok || m.Deleted {
		return nil
	}
	return m
}

// familyHolder returns the ID of the live server other than except that holds family, or "".
func (s *Server) familyHolder(family, except string) string {
	for _, id := range s.mdmServerOrder {
		m := s.mdmServers[id]
		if id != except && !m.Deleted && slices.Contains(m.Families, family) {
			return id
		}
	}
	return ""
}

func (s *Server) assignedDeviceSerials(serverID string) []string {
	var serials []string
	for _, serial := range s.orgDeviceOrder {
		if s.orgDevices[serial].assignedServer == serverID {
			serials = append(serials, serial)
		}
	}
	return serials
}

// mdmServerResource renders a server as a JSON:API resource object. A non-nil fields restricts the attributes to that sparse fieldset.
func (s *Server) mdmServerResource(m *mdmServer, fields []string) map[string]any {
	self := s.URL + "/v1/mdmServers/" + m.id
	var families any
	if len(m.Families) > 0 {
		families = slices.Clone(m.Families)
	}
	attrs := map[string]any{
		"serverName":             m.Name,
		"serverType":             "MDM",
		"status":                 "ACTIVE",
		"enableMdmDisownFlag":    m.DisownFlag,
		"defaultProductFamilies": families,
		"lastConnectedDateTime":  m.lastConnected,
		"lastConnectedIp":        m.lastConnectedIP,
		"createdDateTime":        m.created,
		"updatedDateTime":        m.updated,
	}
	if fields != nil {
		for k := range attrs {
			if !slices.Contains(fields, k) {
				delete(attrs, k)
			}
		}
	}
	return map[string]any{
		"type":       "mdmServers",
		"id":         m.id,
		"attributes": attrs,
		"relationships": map[string]any{
			"devices": map[string]any{"links": map[string]any{
				"self":    self + "/relationships/devices",
				"include": self + "?include=devices",
			}},
		},
		"links": map[string]any{"self": self},
	}
}

// sparseFields parses fields[mdmServers]. It writes a 400 and returns ok=false for a field Apple rejects, such as deviceCount.
func (s *Server) sparseFields(w http.ResponseWriter, r *http.Request) (fields []string, ok bool) {
	v := r.URL.Query().Get("fields[mdmServers]")
	if v == "" {
		return nil, true
	}
	fields = strings.Split(v, ",")
	for _, f := range fields {
		if !slices.Contains(mdmServerFields, f) {
			s.parameterError(w, fmt.Sprintf("'%s' is not a valid field name", f))
			return nil, false
		}
	}
	return fields, true
}

func (s *Server) listMdmServers(w http.ResponseWriter, r *http.Request) {
	fields, ok := s.sparseFields(w, r)
	if !ok || s.unknownFilter(w, r) {
		return
	}
	var live []*mdmServer
	for _, id := range s.mdmServerOrder {
		if m := s.liveMdmServer(id); m != nil {
			live = append(live, m)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(live))
	if !ok {
		return
	}
	data := []any{}
	for _, m := range live[start:end] {
		data = append(data, s.mdmServerResource(m, fields))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) getMdmServer(w http.ResponseWriter, r *http.Request) {
	fields, ok := s.sparseFields(w, r)
	if !ok {
		return
	}
	m := s.liveMdmServer(r.PathValue("id"))
	if m == nil {
		s.notFound(w, "mdmServers", r.PathValue("id"))
		return
	}
	s.writeMdmServer(w, http.StatusOK, m, fields, s.URL+r.URL.Path)
}

func (s *Server) writeMdmServer(w http.ResponseWriter, status int, m *mdmServer, fields []string, self string) {
	writeJSON(w, status, map[string]any{"data": s.mdmServerResource(m, fields), "links": map[string]any{"self": self}})
}

func (s *Server) createMdmServer(w http.ResponseWriter, r *http.Request) {
	var req mdmServerRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	switch {
	case req.Data.Type != "mdmServers":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'mdmServers'", req.Data.Type))
	case a.ServerName == nil || *a.ServerName == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'serverName' is required")
	case a.ServerCertificate == nil || a.ServerCertificate.Data == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'serverCertificate' is required")
	case a.DefaultProductFamilies != nil:
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'defaultProductFamilies' can only be set by updating the server")
	default:
		disown := true
		if a.EnableMdmDisownFlag != nil {
			disown = *a.EnableMdmDisownFlag
		}
		m := s.newMdmServer(*a.ServerName, nil, disown, *a.ServerCertificate)
		s.writeMdmServer(w, http.StatusCreated, m, nil, s.URL+"/v1/mdmServers")
	}
}

// updateMdmServer applies a PATCH atomically: every attribute is validated before any is applied. Live Apple behaviors reproduced here: a product family held by another server is refused with 409 STATE_ERROR naming the holder, an empty defaultProductFamilies list reads back as null, and every PATCH carrying serverCertificate counts as a certificate change (and so a token reset) even when the certificate is identical.
func (s *Server) updateMdmServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m := s.liveMdmServer(id)
	if m == nil {
		s.notFound(w, "mdmServers", id)
		return
	}
	var req mdmServerRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	switch {
	case req.Data.Type != "mdmServers":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'mdmServers'", req.Data.Type))
		return
	case req.Data.ID != id:
		s.entityError(w, "ID.INVALID", fmt.Sprintf("The id '%s' in the request body does not match the id '%s' in the URL", req.Data.ID, id))
		return
	case a.ServerName != nil && *a.ServerName == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'serverName' must not be empty")
		return
	case a.ServerCertificate != nil && a.ServerCertificate.Data == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'serverCertificate' must include data")
		return
	}
	if a.DefaultProductFamilies != nil {
		for _, f := range *a.DefaultProductFamilies {
			if _, ok := familyDisplayNames[f]; !ok {
				s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid value for 'defaultProductFamilies'", f))
				return
			}
		}
		for _, f := range *a.DefaultProductFamilies {
			if holder := s.familyHolder(f, id); holder != "" {
				s.stateError(w, fmt.Sprintf("FAILED_PRECONDITION: Product family %s is already assigned to server %s", familyDisplayNames[f], holder))
				return
			}
		}
	}

	if a.ServerName != nil {
		m.Name = *a.ServerName
	}
	if a.EnableMdmDisownFlag != nil {
		m.DisownFlag = *a.EnableMdmDisownFlag
	}
	if a.DefaultProductFamilies != nil {
		m.Families = nilIfEmpty(slices.Clone(*a.DefaultProductFamilies))
	}
	if a.ServerCertificate != nil {
		m.CertificatePatches++
		m.CertificateName = a.ServerCertificate.Name
		m.CertificateData = a.ServerCertificate.Data
	}
	m.updated = now()
	s.writeMdmServer(w, http.StatusOK, m, nil, s.URL+r.URL.Path)
}

// deleteMdmServer refuses with 409 while devices are assigned to the server or it holds default product families, as Apple does. The detail texts are the fake's own; Apple's were not captured.
func (s *Server) deleteMdmServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m := s.liveMdmServer(id)
	if m == nil {
		s.notFound(w, "mdmServers", id)
		return
	}
	if n := len(s.assignedDeviceSerials(id)); n > 0 {
		s.stateError(w, fmt.Sprintf("FAILED_PRECONDITION: Server %s has %d assigned devices", id, n))
		return
	}
	if len(m.Families) > 0 {
		s.stateError(w, fmt.Sprintf("FAILED_PRECONDITION: Server %s is the default server for product families %s", id, strings.Join(m.Families, ", ")))
		return
	}
	m.Deleted = true
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listMdmServerDeviceLinkages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.liveMdmServer(id) == nil {
		s.notFound(w, "mdmServers", id)
		return
	}
	serials := s.assignedDeviceSerials(id)
	start, end, meta, links, ok := s.paginate(w, r, len(serials))
	if !ok {
		return
	}
	data := []any{}
	for _, serial := range serials[start:end] {
		data = append(data, map[string]any{"type": "orgDevices", "id": serial})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}
