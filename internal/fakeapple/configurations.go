// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"howett.net/plist"
)

// configurationPlatforms are the values Apple accepts in configuredForPlatforms.
var configurationPlatforms = []string{"PLATFORM_MACOS", "PLATFORM_IOS", "PLATFORM_TVOS", "PLATFORM_VISIONOS"}

// ConfigurationState is the fake's view of a configuration, for test assertions.
type ConfigurationState struct {
	Type      string
	Name      string
	Platforms []string
	Profile   string
	Filename  string
	Deleted   bool
}

type configuration struct {
	id      string
	created string
	updated string
	ConfigurationState
}

type configurationCustomSettings struct {
	ConfigurationProfile *string `json:"configurationProfile"`
	Filename             *string `json:"filename"`
}

type configurationAttributes struct {
	Type                   *string                      `json:"type"`
	Name                   *string                      `json:"name"`
	ConfiguredForPlatforms *[]string                    `json:"configuredForPlatforms"`
	CustomSettingsValues   *configurationCustomSettings `json:"customSettingsValues"`
}

type configurationRequest struct {
	Data struct {
		Type       string                  `json:"type"`
		ID         string                  `json:"id"`
		Attributes configurationAttributes `json:"attributes"`
	} `json:"data"`
}

func (s *Server) configurationRoutes() []route {
	return []route{
		{pattern: "GET /v1/configurations", handler: s.listConfigurations},
		{pattern: "POST /v1/configurations", handler: s.createConfiguration},
		{pattern: "GET /v1/configurations/{id}", handler: s.getConfiguration},
		{pattern: "PATCH /v1/configurations/{id}", handler: s.updateConfiguration},
		{pattern: "DELETE /v1/configurations/{id}", handler: s.deleteConfiguration},
	}
}

// AddConfiguration creates a custom-setting configuration as if it had been made in the portal and returns its ID. The profile is stored exactly as given.
func (s *Server) AddConfiguration(name string, platforms []string, profile, filename string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range platforms {
		if !slices.Contains(configurationPlatforms, p) {
			s.t.Fatalf("fakeapple: unknown configuration platform %q", p)
		}
	}
	return s.newConfiguration(name, platforms, profile, filename).id
}

// Configuration returns the state of the configuration with the given ID, including configurations deleted through the API.
func (s *Server) Configuration(id string) ConfigurationState {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.configurations[id]
	if !ok {
		s.t.Fatalf("fakeapple: no configuration %q", id)
	}
	st := c.ConfigurationState
	st.Platforms = slices.Clone(st.Platforms)
	return st
}

// ReformatConfigurationProfiles makes the fake store every profile written afterwards (create or update) the way a server that parses and re-serializes it would: same property list values, but with dictionary keys sorted, two-space indentation and its own XML header. Tests use it to check that reformatting is not reported as drift.
func (s *Server) ReformatConfigurationProfiles() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configurationReformat = true
}

func (s *Server) newConfiguration(name string, platforms []string, profile, filename string) *configuration {
	ts := now()
	c := &configuration{
		id:      newUUID(),
		created: ts,
		updated: ts,
		ConfigurationState: ConfigurationState{
			Type:      "CUSTOM_SETTING",
			Name:      name,
			Platforms: nilIfEmpty(slices.Clone(platforms)),
			Profile:   profile,
			Filename:  filename,
		},
	}
	s.configurations[c.id] = c
	s.configurationOrder = append(s.configurationOrder, c.id)
	return c
}

func (s *Server) liveConfiguration(id string) *configuration {
	c, ok := s.configurations[id]
	if !ok || c.Deleted {
		return nil
	}
	return c
}

// storedProfile returns the profile as the fake keeps it, reformatted when ReformatConfigurationProfiles is on. ok is false when the profile is not a property list.
func (s *Server) storedProfile(profile string) (string, bool) {
	var v any
	format, err := plist.Unmarshal([]byte(profile), &v)
	if err != nil || (format != plist.XMLFormat && format != plist.BinaryFormat) {
		return "", false
	}
	if !s.configurationReformat {
		return profile, true
	}
	out, err := plist.MarshalIndent(v, plist.XMLFormat, "  ")
	if err != nil {
		return "", false
	}
	return string(out), true
}

func (s *Server) configurationResource(c *configuration) map[string]any {
	var platforms any
	if len(c.Platforms) > 0 {
		platforms = slices.Clone(c.Platforms)
	}
	return map[string]any{
		"type": "configurations",
		"id":   c.id,
		"attributes": map[string]any{
			"type":                   c.Type,
			"name":                   c.Name,
			"configuredForPlatforms": platforms,
			"customSettingsValues": map[string]any{
				"configurationProfile": c.Profile,
				"filename":             c.Filename,
			},
			"createdDateTime": c.created,
			"updatedDateTime": c.updated,
		},
		"links": map[string]any{"self": s.URL + "/v1/configurations/" + c.id},
	}
}

func (s *Server) writeConfiguration(w http.ResponseWriter, status int, c *configuration, self string) {
	writeJSON(w, status, map[string]any{"data": s.configurationResource(c), "links": map[string]any{"self": self}})
}

func (s *Server) listConfigurations(w http.ResponseWriter, r *http.Request) {
	if s.unknownFilter(w, r) {
		return
	}
	var live []*configuration
	for _, id := range s.configurationOrder {
		if c := s.liveConfiguration(id); c != nil {
			live = append(live, c)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(live))
	if !ok {
		return
	}
	data := []any{}
	for _, c := range live[start:end] {
		data = append(data, s.configurationResource(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) getConfiguration(w http.ResponseWriter, r *http.Request) {
	c := s.liveConfiguration(r.PathValue("id"))
	if c == nil {
		s.notFound(w, "configurations", r.PathValue("id"))
		return
	}
	s.writeConfiguration(w, http.StatusOK, c, s.URL+r.URL.Path)
}

// validPlatforms writes an entity error and returns false when platforms holds a value Apple does not accept.
func (s *Server) validPlatforms(w http.ResponseWriter, platforms *[]string) bool {
	if platforms == nil {
		return true
	}
	for _, p := range *platforms {
		if !slices.Contains(configurationPlatforms, p) {
			s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid value for 'configuredForPlatforms'", p))
			return false
		}
	}
	return true
}

// createConfiguration accepts only custom-setting configurations with a configuration profile, the only kind the API creates. The filename is optional and must end in .mobileconfig; when it is left out a default is made from the ID, as Apple does (the exact form of Apple's default is not known, so the fake uses <ID>.mobileconfig).
func (s *Server) createConfiguration(w http.ResponseWriter, r *http.Request) {
	var req configurationRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	cs := a.CustomSettingsValues
	switch {
	case req.Data.Type != "configurations":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'configurations'", req.Data.Type))
		return
	case a.Type == nil || *a.Type != "CUSTOM_SETTING":
		s.entityError(w, "ATTRIBUTE.INVALID", "Only configurations of type 'CUSTOM_SETTING' can be created")
		return
	case a.Name == nil || *a.Name == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'name' is required")
		return
	case cs == nil || cs.ConfigurationProfile == nil || *cs.ConfigurationProfile == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'customSettingsValues.configurationProfile' is required")
		return
	case cs.Filename != nil && !strings.HasSuffix(*cs.Filename, ".mobileconfig"):
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'customSettingsValues.filename' must end in '.mobileconfig'")
		return
	}
	if !s.validPlatforms(w, a.ConfiguredForPlatforms) {
		return
	}
	profile, ok := s.storedProfile(*cs.ConfigurationProfile)
	if !ok {
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'customSettingsValues.configurationProfile' is not a valid property list")
		return
	}
	var platforms []string
	if a.ConfiguredForPlatforms != nil {
		platforms = *a.ConfiguredForPlatforms
	}
	var filename string
	if cs.Filename != nil {
		filename = *cs.Filename
	}
	c := s.newConfiguration(*a.Name, platforms, profile, filename)
	if c.Filename == "" {
		c.Filename = c.id + ".mobileconfig"
	}
	s.writeConfiguration(w, http.StatusCreated, c, s.URL+"/v1/configurations")
}

// updateConfiguration applies a PATCH atomically and always moves updatedDateTime forward, even when nothing changed. An empty configuredForPlatforms list clears the platforms; an absent one leaves them alone.
func (s *Server) updateConfiguration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := s.liveConfiguration(id)
	if c == nil {
		s.notFound(w, "configurations", id)
		return
	}
	var req configurationRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	cs := a.CustomSettingsValues
	switch {
	case req.Data.Type != "configurations":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'configurations'", req.Data.Type))
		return
	case req.Data.ID != id:
		s.entityError(w, "ID.INVALID", fmt.Sprintf("The id '%s' in the request body does not match the id '%s' in the URL", req.Data.ID, id))
		return
	case a.Type != nil:
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'type' cannot be changed")
		return
	case a.Name != nil && *a.Name == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'name' must not be empty")
		return
	case cs != nil && cs.Filename != nil && !strings.HasSuffix(*cs.Filename, ".mobileconfig"):
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'customSettingsValues.filename' must end in '.mobileconfig'")
		return
	}
	if !s.validPlatforms(w, a.ConfiguredForPlatforms) {
		return
	}
	profile := c.Profile
	if cs != nil && cs.ConfigurationProfile != nil {
		var ok bool
		if profile, ok = s.storedProfile(*cs.ConfigurationProfile); !ok {
			s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'customSettingsValues.configurationProfile' is not a valid property list")
			return
		}
	}

	if a.Name != nil {
		c.Name = *a.Name
	}
	if a.ConfiguredForPlatforms != nil {
		c.Platforms = nilIfEmpty(slices.Clone(*a.ConfiguredForPlatforms))
	}
	c.Profile = profile
	if cs != nil && cs.Filename != nil {
		c.Filename = *cs.Filename
	}
	c.updated = later(c.updated)
	s.writeConfiguration(w, http.StatusOK, c, s.URL+r.URL.Path)
}

func (s *Server) deleteConfiguration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := s.liveConfiguration(id)
	if c == nil {
		s.notFound(w, "configurations", id)
		return
	}
	c.Deleted = true
	w.WriteHeader(http.StatusNoContent)
}

// later returns the current time, or one millisecond after prev when the clock has not moved past it, so every write changes the timestamp.
func later(prev string) string {
	ts := now()
	if ts > prev {
		return ts
	}
	p, err := time.Parse(timestampLayout, prev)
	if err != nil {
		return ts
	}
	return p.Add(time.Millisecond).Format(timestampLayout)
}
