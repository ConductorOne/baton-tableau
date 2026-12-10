package tableaumock

import (
	"fmt"
	"net/http"
)

type ResourceKind string

const (
	ResourceProject         ResourceKind = "project"
	ResourceDefaultWorkbook ResourceKind = "defaultWorkbook"
	ResourceWorkbook        ResourceKind = "workbook"
	ResourceView            ResourceKind = "view"
)

type GranteeKind string

const (
	GranteeUser  GranteeKind = "user"
	GranteeGroup GranteeKind = "group"
)

const (
	ModeAllow = "Allow"
	ModeDeny  = "Deny"
)

var validCapabilities = map[string]bool{
	"AddComment":             true,
	"ChangeHierarchy":        true,
	"ChangePermissions":      true,
	"Connect":                true,
	"CreateRefreshMetrics":   true,
	"Delete":                 true,
	"Execute":                true,
	"ExportData":             true,
	"ExportImage":            true,
	"ExportXml":              true,
	"ExtractRefresh":         true,
	"Filter":                 true,
	"InheritedProjectLeader": true,
	"ProjectLeader":          true,
	"Read":                   true,
	"RunExplainData":         true,
	"SaveAs":                 true,
	"ShareView":              true,
	"ViewComments":           true,
	"ViewUnderlyingData":     true,
	"WebAuthoring":           true,
	"WebAuthoringForFlows":   true,
	"Write":                  true,
}

type Grant struct {
	Resource   ResourceKind
	ResourceID string
	Grantee    GranteeKind
	GranteeID  string
	Capability string
	Mode       string
}

type resourceKey struct {
	kind ResourceKind
	id   string
}

func (s *Store) GrantPermission(g Grant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkResourceLocked(g.Resource, g.ResourceID); err != nil {
		return err
	}
	if err := s.checkGrantLocked(g); err != nil {
		return err
	}
	s.applyGrantLocked(g)
	return nil
}

func (s *Store) Permissions(kind ResourceKind, resourceID string) []Grant {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Grant(nil), s.grants[resourceKey{kind, resourceID}]...)
}

func (s *Store) HasPermission(g Grant) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, existing := range s.grants[resourceKey{g.Resource, g.ResourceID}] {
		if existing == g {
			return true
		}
	}
	return false
}

func (s *Store) checkResourceLocked(kind ResourceKind, id string) error {
	switch kind {
	case ResourceProject, ResourceDefaultWorkbook:
		if _, ok := s.projects.get(id); !ok {
			return errProjectNotFound(id)
		}
	case ResourceWorkbook:
		if _, ok := s.workbooks.get(id); !ok {
			return errWorkbookNotFound(id)
		}
	case ResourceView:
		if _, ok := s.views.get(id); !ok {
			return errViewNotFound(id)
		}
	default:
		return fmt.Errorf("tableaumock: unknown resource kind %q", kind)
	}
	return nil
}

func (s *Store) checkViewEditableLocked(viewID string) error {
	v, _ := s.views.get(viewID)
	if w, ok := s.workbooks.get(v.WorkbookID); ok && w.ShowTabs {
		return errViewPermissionsInherited(viewID)
	}
	return nil
}

func (s *Store) checkGrantLocked(g Grant) error {
	if !validCapabilities[g.Capability] || (g.Mode != ModeAllow && g.Mode != ModeDeny) {
		return errCapabilityNotFound(g.Capability, g.Mode)
	}
	return s.checkGranteeLocked(g.Grantee, g.GranteeID)
}

func (s *Store) checkGranteeLocked(kind GranteeKind, id string) error {
	switch kind {
	case GranteeUser:
		if _, ok := s.users.get(id); !ok {
			return errUserNotFound(id)
		}
	case GranteeGroup:
		if _, ok := s.groups.get(id); !ok {
			return errGroupNotFound(id)
		}
	default:
		return errBadRequest(payloadMalformed)
	}
	return nil
}

func (s *Store) applyGrantLocked(g Grant) {
	key := resourceKey{g.Resource, g.ResourceID}
	grants := s.grants[key]
	for i, existing := range grants {
		if existing.Grantee == g.Grantee && existing.GranteeID == g.GranteeID && existing.Capability == g.Capability {
			grants[i] = g
			return
		}
	}
	s.grants[key] = append(grants, g)
}

func (s *Store) putPermissions(kind ResourceKind, resourceID string, grants []Grant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkResourceLocked(kind, resourceID); err != nil {
		return err
	}
	if kind == ResourceView {
		if err := s.checkViewEditableLocked(resourceID); err != nil {
			return err
		}
	}
	if len(grants) == 0 {
		return errBadRequest(payloadMalformed)
	}
	for _, g := range grants {
		if err := s.checkGrantLocked(g); err != nil {
			return err
		}
	}
	for _, g := range grants {
		s.applyGrantLocked(g)
	}
	return nil
}

func (s *Store) deletePermission(g Grant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkResourceLocked(g.Resource, g.ResourceID); err != nil {
		return err
	}
	if g.Resource == ResourceView {
		if err := s.checkViewEditableLocked(g.ResourceID); err != nil {
			return err
		}
	}
	if !validCapabilities[g.Capability] || (g.Mode != ModeAllow && g.Mode != ModeDeny) {
		return errCapabilityNotFound(g.Capability, g.Mode)
	}
	if err := s.checkGranteeLocked(g.Grantee, g.GranteeID); err != nil {
		return err
	}
	key := resourceKey{g.Resource, g.ResourceID}
	grants := s.grants[key]
	for i, existing := range grants {
		if existing == g {
			s.grants[key] = append(grants[:i:i], grants[i+1:]...)
			return nil
		}
	}
	if g.Resource == ResourceDefaultWorkbook {
		return newAPIError(http.StatusNotFound, "404021", summaryNotFound,
			fmt.Sprintf("Capability '%s' with mode '%s' was not assigned to '%s' '%s'.", g.Capability, g.Mode, g.Grantee, g.GranteeID))
	}
	return newAPIError(http.StatusNotFound, "404014", summaryNotFound,
		fmt.Sprintf("%s '%s' does not have capability '%s' set for %s '%s' with mode '%s'. No permission to delete.",
			resourceLabel(g.Resource), g.ResourceID, g.Capability, g.Grantee, g.GranteeID, g.Mode))
}

func resourceLabel(kind ResourceKind) string {
	switch kind {
	case ResourceProject, ResourceDefaultWorkbook:
		return "Project"
	case ResourceWorkbook:
		return "Workbook"
	case ResourceView:
		return "View"
	default:
		return string(kind)
	}
}
