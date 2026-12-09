// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// BlueprintRelationships lists a blueprint's six relationships in the order Apple documents them. Each is also the JSON:API type of its members.
var BlueprintRelationships = []string{"apps", "configurations", "packages", "orgDevices", "users", "userGroups"}

// blueprintMemberRelationships are the relationships of which Apple requires at least one member when a blueprint is created.
var blueprintMemberRelationships = []string{"orgDevices", "users", "userGroups"}

// blueprintResourceRelationships are the relationships of which Apple also requires at least one entry when a blueprint is created.
var blueprintResourceRelationships = []string{"apps", "packages", "configurations"}

// BlueprintState is the fake's view of a blueprint, for test assertions. Relationships maps each relationship name to its member IDs in the order they were attached.
type BlueprintState struct {
	Name          string
	Description   string
	Relationships map[string][]string
	Deleted       bool
}

type blueprint struct {
	id      string
	created string
	updated string
	BlueprintState

	lagNextWrite bool
	stale        map[string][]string
}

type blueprintLinkage struct {
	Data []struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"data"`
}

type blueprintAttributes struct {
	Name        *string              `json:"name"`
	Description blueprintDescription `json:"description"`
}

// blueprintDescription records whether a request carried a description at all. Apple stores no description as an empty string, so a JSON null and "" both mean no description.
type blueprintDescription struct {
	set   bool
	value string
}

func (d *blueprintDescription) UnmarshalJSON(data []byte) error {
	d.set = true
	if string(data) == "null" {
		d.value = ""
		return nil
	}
	return json.Unmarshal(data, &d.value)
}

type blueprintRequest struct {
	Data struct {
		Type          string                       `json:"type"`
		ID            string                       `json:"id"`
		Attributes    *blueprintAttributes         `json:"attributes"`
		Relationships map[string]*blueprintLinkage `json:"relationships"`
	} `json:"data"`
}

func (s *Server) blueprintRoutes() []route {
	return []route{
		{pattern: "GET /v1/blueprints", handler: s.listBlueprints},
		{pattern: "POST /v1/blueprints", handler: s.createBlueprint},
		{pattern: "GET /v1/blueprints/{id}", handler: s.getBlueprint},
		{pattern: "PATCH /v1/blueprints/{id}", handler: s.updateBlueprint},
		{pattern: "DELETE /v1/blueprints/{id}", handler: s.deleteBlueprint},
		{pattern: "GET /v1/blueprints/{id}/relationships/{rel}", handler: s.listBlueprintLinkages},
		{pattern: "POST /v1/blueprints/{id}/relationships/{rel}", handler: s.addBlueprintLinkages},
		{pattern: "DELETE /v1/blueprints/{id}/relationships/{rel}", handler: s.removeBlueprintLinkages},
	}
}

// AddBlueprint creates a blueprint as if it had been made in the portal, with the given relationship members, and returns its ID. Unlike the API it does not require a member or an app, package or configuration.
func (s *Server) AddBlueprint(name string, relationships map[string][]string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for rel := range relationships {
		s.mustBlueprintRelationship(rel)
	}
	b := s.newBlueprint(name, "")
	for rel, ids := range relationships {
		b.Relationships[rel] = addIDs(nil, ids)
	}
	return b.id
}

// AttachToBlueprint adds members to a blueprint relationship as if done in the portal, outside Terraform.
func (s *Server) AttachToBlueprint(id, relationship string, ids ...string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mustBlueprintRelationship(relationship)
	b := s.mustBlueprint(id)
	b.Relationships[relationship] = addIDs(b.Relationships[relationship], ids)
	b.updated = now()
}

// SetBlueprintDescription changes a blueprint's description as if done in the portal, outside Terraform.
func (s *Server) SetBlueprintDescription(id, description string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.mustBlueprint(id)
	b.Description = description
	b.updated = now()
}

// Blueprint returns the state of the blueprint with the given ID, including blueprints deleted through the API.
func (s *Server) Blueprint(id string) BlueprintState {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.mustBlueprint(id)
	st := b.BlueprintState
	st.Relationships = map[string][]string{}
	for rel, ids := range b.Relationships {
		st.Relationships[rel] = slices.Clone(ids)
	}
	return st
}

// BlueprintIDs returns the IDs of every blueprint created so far, deleted ones included, in creation order.
func (s *Server) BlueprintIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.blueprintOrder)
}

/*
LagNextBlueprintWrite reproduces Apple's read-after-write lag on blueprint relationships. After the next write to the blueprint with the given ID (an empty ID means the next blueprint created through the API), the first GET of each relationship that write changed returns the members as they were before the write. Later GETs see the write.

Arming it for a blueprint that does not exist yet with an empty ID covers create, which carries the relationships inline.
*/
func (s *Server) LagNextBlueprintWrite(id string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		s.blueprintLagCreate = true
		return
	}
	s.mustBlueprint(id).lagNextWrite = true
}

func (s *Server) mustBlueprint(id string) *blueprint {
	s.t.Helper()
	b, ok := s.blueprints[id]
	if !ok {
		s.t.Fatalf("fakeapple: no blueprint %q", id)
	}
	return b
}

func (s *Server) mustBlueprintRelationship(rel string) {
	s.t.Helper()
	if !slices.Contains(BlueprintRelationships, rel) {
		s.t.Fatalf("fakeapple: %q is not a blueprint relationship", rel)
	}
}

func (s *Server) newBlueprint(name, description string) *blueprint {
	ts := now()
	b := &blueprint{
		id:      newUUID(),
		created: ts,
		updated: ts,
		BlueprintState: BlueprintState{
			Name:          name,
			Description:   description,
			Relationships: map[string][]string{},
		},
	}
	s.blueprints[b.id] = b
	s.blueprintOrder = append(s.blueprintOrder, b.id)
	return b
}

func (s *Server) liveBlueprint(id string) *blueprint {
	b, ok := s.blueprints[id]
	if !ok || b.Deleted {
		return nil
	}
	return b
}

// writeRelationship replaces a relationship's members, recording the old members as the stale read when a lag is armed for this write.
func (b *blueprint) writeRelationship(rel string, ids []string, lag bool) {
	if lag && !slices.Equal(b.Relationships[rel], ids) {
		if b.stale == nil {
			b.stale = map[string][]string{}
		}
		b.stale[rel] = slices.Clone(b.Relationships[rel])
	}
	b.Relationships[rel] = ids
}

func addIDs(current, ids []string) []string {
	out := slices.Clone(current)
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) blueprintResource(b *blueprint) map[string]any {
	self := s.URL + "/v1/blueprints/" + b.id
	rels := map[string]any{}
	for _, rel := range BlueprintRelationships {
		rels[rel] = map[string]any{"links": map[string]any{
			"self":    self + "/relationships/" + rel,
			"include": self + "?include=" + rel,
		}}
	}
	return map[string]any{
		"type": "blueprints",
		"id":   b.id,
		"attributes": map[string]any{
			"name":                b.Name,
			"description":         b.Description,
			"status":              "ACTIVE",
			"appLicenseDeficient": false,
			"createdDateTime":     b.created,
			"updatedDateTime":     b.updated,
		},
		"relationships": rels,
		"links":         map[string]any{"self": self},
	}
}

func (s *Server) writeBlueprint(w http.ResponseWriter, status int, b *blueprint, self string) {
	writeJSON(w, status, map[string]any{"data": s.blueprintResource(b), "links": map[string]any{"self": self}})
}

// linkageIDs validates relationship linkage data against the relationship name. It writes a 409 and returns ok=false for a member of the wrong type.
func (s *Server) linkageIDs(w http.ResponseWriter, rel string, l *blueprintLinkage) (ids []string, ok bool) {
	if l == nil {
		return nil, true
	}
	for _, d := range l.Data {
		if d.Type != rel {
			s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type '%s'", d.Type, rel))
			return nil, false
		}
		if d.ID == "" {
			s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("A member of '%s' has no id", rel))
			return nil, false
		}
		ids = append(ids, d.ID)
	}
	return ids, true
}

// requestRelationships validates the relationships member of a create or update body and returns the members per relationship.
func (s *Server) requestRelationships(w http.ResponseWriter, req *blueprintRequest) (map[string][]string, bool) {
	out := map[string][]string{}
	for rel, l := range req.Data.Relationships {
		if !slices.Contains(BlueprintRelationships, rel) {
			s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("'%s' is not a relationship of 'blueprints'", rel))
			return nil, false
		}
		ids, ok := s.linkageIDs(w, rel, l)
		if !ok {
			return nil, false
		}
		out[rel] = ids
	}
	return out, true
}

func (s *Server) listBlueprints(w http.ResponseWriter, r *http.Request) {
	if s.unknownFilter(w, r) {
		return
	}
	var live []*blueprint
	for _, id := range s.blueprintOrder {
		if b := s.liveBlueprint(id); b != nil {
			live = append(live, b)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(live))
	if !ok {
		return
	}
	data := []any{}
	for _, b := range live[start:end] {
		data = append(data, s.blueprintResource(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) getBlueprint(w http.ResponseWriter, r *http.Request) {
	b := s.liveBlueprint(r.PathValue("id"))
	if b == nil {
		s.notFound(w, "blueprints", r.PathValue("id"))
		return
	}
	s.writeBlueprint(w, http.StatusOK, b, s.URL+r.URL.Path)
}

// createBlueprint requires at least one orgDevices, users or userGroups member and at least one apps, packages or configurations entry, refusing otherwise with Apple's 409s (codes and details verified live).
func (s *Server) createBlueprint(w http.ResponseWriter, r *http.Request) {
	var req blueprintRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if req.Data.Type != "blueprints" {
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'blueprints'", req.Data.Type))
		return
	}
	if req.Data.Attributes == nil || req.Data.Attributes.Name == nil || *req.Data.Attributes.Name == "" {
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'name' is required")
		return
	}
	rels, ok := s.requestRelationships(w, &req)
	if !ok {
		return
	}
	if !slices.ContainsFunc(blueprintMemberRelationships, func(rel string) bool { return len(rels[rel]) > 0 }) {
		s.entityError(w, "RELATIONSHIP.INVALID.MISSING_MEMBERS", "Missing required data. The request is missing the required 'orgDevices/user/userGroups' members. At least one must be provided.")
		return
	}
	if !slices.ContainsFunc(blueprintResourceRelationships, func(rel string) bool { return len(rels[rel]) > 0 }) {
		s.entityError(w, "RELATIONSHIP.INVALID.MISSING_RESOURCES", "Missing required data. The request is missing the required 'apps/packages/configurations' resource. At least one must be provided.")
		return
	}
	b := s.newBlueprint(*req.Data.Attributes.Name, req.Data.Attributes.Description.value)
	lag := s.blueprintLagCreate
	s.blueprintLagCreate = false
	for rel, ids := range rels {
		b.writeRelationship(rel, addIDs(nil, ids), lag)
	}
	s.writeBlueprint(w, http.StatusCreated, b, s.URL+"/v1/blueprints")
}

// updateBlueprint applies name and description (null or "" clears the description, as on Apple). A relationships member replaces the listed relationships.
func (s *Server) updateBlueprint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	b := s.liveBlueprint(id)
	if b == nil {
		s.notFound(w, "blueprints", id)
		return
	}
	var req blueprintRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	switch {
	case req.Data.Type != "blueprints":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'blueprints'", req.Data.Type))
		return
	case req.Data.ID != id:
		s.entityError(w, "ID.INVALID", fmt.Sprintf("The id '%s' in the request body does not match the id '%s' in the URL", req.Data.ID, id))
		return
	case req.Data.Attributes != nil && req.Data.Attributes.Name != nil && *req.Data.Attributes.Name == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'name' must not be empty")
		return
	}
	rels, ok := s.requestRelationships(w, &req)
	if !ok {
		return
	}
	if a := req.Data.Attributes; a != nil {
		if a.Name != nil {
			b.Name = *a.Name
		}
		if a.Description.set {
			b.Description = a.Description.value
		}
	}
	lag := b.lagNextWrite && len(rels) > 0
	if lag {
		b.lagNextWrite = false
	}
	for rel, ids := range rels {
		b.writeRelationship(rel, addIDs(nil, ids), lag)
	}
	b.updated = now()
	s.writeBlueprint(w, http.StatusOK, b, s.URL+r.URL.Path)
}

func (s *Server) deleteBlueprint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	b := s.liveBlueprint(id)
	if b == nil {
		s.notFound(w, "blueprints", id)
		return
	}
	b.Deleted = true
	w.WriteHeader(http.StatusNoContent)
}

// blueprintForLinkages returns the live blueprint and relationship named in the path, writing a 404 when either does not exist.
func (s *Server) blueprintForLinkages(w http.ResponseWriter, r *http.Request) (*blueprint, string) {
	id, rel := r.PathValue("id"), r.PathValue("rel")
	if !slices.Contains(BlueprintRelationships, rel) {
		s.writeError(w, http.StatusNotFound, "NOT_FOUND", "The specified resource does not exist", fmt.Sprintf("The relationship '%s' does not exist on 'blueprints'", rel))
		return nil, ""
	}
	b := s.liveBlueprint(id)
	if b == nil {
		s.notFound(w, "blueprints", id)
		return nil, ""
	}
	return b, rel
}

func (s *Server) listBlueprintLinkages(w http.ResponseWriter, r *http.Request) {
	b, rel := s.blueprintForLinkages(w, r)
	if b == nil {
		return
	}
	ids := b.Relationships[rel]
	if old, ok := b.stale[rel]; ok {
		ids = old
		delete(b.stale, rel)
	}
	start, end, meta, links, ok := s.paginate(w, r, len(ids))
	if !ok {
		return
	}
	data := []any{}
	for _, id := range ids[start:end] {
		data = append(data, map[string]any{"type": rel, "id": id})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) changeBlueprintLinkages(w http.ResponseWriter, r *http.Request, apply func(current, ids []string) []string) {
	b, rel := s.blueprintForLinkages(w, r)
	if b == nil {
		return
	}
	var req blueprintLinkage
	if !s.decodeBody(w, r, &req) {
		return
	}
	ids, ok := s.linkageIDs(w, rel, &req)
	if !ok {
		return
	}
	if len(ids) == 0 {
		s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("The request must include at least one '%s' member", rel))
		return
	}
	lag := b.lagNextWrite
	b.lagNextWrite = false
	b.writeRelationship(rel, apply(b.Relationships[rel], ids), lag)
	b.updated = now()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addBlueprintLinkages(w http.ResponseWriter, r *http.Request) {
	s.changeBlueprintLinkages(w, r, addIDs)
}

func (s *Server) removeBlueprintLinkages(w http.ResponseWriter, r *http.Request) {
	s.changeBlueprintLinkages(w, r, func(current, ids []string) []string {
		return slices.DeleteFunc(slices.Clone(current), func(id string) bool { return slices.Contains(ids, id) })
	})
}

// BlueprintRelationshipRequests counts requests of the given method (any when empty) to one relationship endpoint of any blueprint.
func (s *Server) BlueprintRelationshipRequests(method, relationship string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.requests {
		if (method == "" || r.Method == method) && strings.HasPrefix(r.Path, "/v1/blueprints/") && strings.HasSuffix(r.Path, "/relationships/"+relationship) {
			n++
		}
	}
	return n
}
