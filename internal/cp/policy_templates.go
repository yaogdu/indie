package cp

import (
	"embed"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/policy"
)

type PolicyTemplateSummary struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Posture        string   `json:"posture"`
	Category       string   `json:"category,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	RecommendedFor []string `json:"recommended_for,omitempty"`
	RuleCount      int      `json:"rule_count"`
	PolicyHash     string   `json:"policy_hash,omitempty"`
}

type PolicyTemplateDetail struct {
	PolicyTemplateSummary
	Summary        string                `json:"summary,omitempty"`
	Notes          []string              `json:"notes,omitempty"`
	YAMLContent    string                `json:"yaml_content"`
	ValidateReport policy.ValidateReport `json:"validate_report"`
	TestReport     policy.TestReport     `json:"test_report"`
}

type policyTemplateListResponse struct {
	GeneratedAt time.Time               `json:"generated_at"`
	Items       []PolicyTemplateSummary `json:"items"`
}

type policyTemplateDraftResponse struct {
	GeneratedAt time.Time             `json:"generated_at"`
	Template    PolicyTemplateSummary `json:"template"`
	Draft       PolicyDraft           `json:"draft"`
}

type policyTemplateAsset struct {
	ID             string   `yaml:"id"`
	Name           string   `yaml:"name"`
	Description    string   `yaml:"description"`
	Summary        string   `yaml:"summary"`
	Posture        string   `yaml:"posture"`
	Category       string   `yaml:"category"`
	Tags           []string `yaml:"tags"`
	RecommendedFor []string `yaml:"recommended_for"`
	Notes          []string `yaml:"notes"`
	PolicyYAML     string   `yaml:"policy_yaml"`
}

type policyTemplateCatalog struct {
	order []string
	items map[string]PolicyTemplateDetail
}

type policyTemplateCreateDraftRequest struct {
	DraftID string `json:"draft_id,omitempty"`
}

//go:embed policy/templates/*.yaml
var policyTemplateFS embed.FS

var (
	policyTemplateCatalogOnce sync.Once
	policyTemplateCatalogData policyTemplateCatalog
	policyTemplateCatalogErr  error
)

func loadPolicyTemplateCatalog() (policyTemplateCatalog, error) {
	policyTemplateCatalogOnce.Do(func() {
		entries, err := policyTemplateFS.ReadDir("policy/templates")
		if err != nil {
			policyTemplateCatalogErr = fmt.Errorf("read policy template directory: %w", err)
			return
		}
		catalog := policyTemplateCatalog{items: make(map[string]PolicyTemplateDetail, len(entries))}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".yaml") {
				continue
			}
			raw, err := policyTemplateFS.ReadFile("policy/templates/" + entry.Name())
			if err != nil {
				policyTemplateCatalogErr = fmt.Errorf("read policy template %s: %w", entry.Name(), err)
				return
			}
			var asset policyTemplateAsset
			if err := yaml.Unmarshal(raw, &asset); err != nil {
				policyTemplateCatalogErr = fmt.Errorf("parse policy template %s: %w", entry.Name(), err)
				return
			}
			detail, err := buildPolicyTemplateDetail(asset)
			if err != nil {
				policyTemplateCatalogErr = fmt.Errorf("load policy template %s: %w", entry.Name(), err)
				return
			}
			if _, exists := catalog.items[detail.ID]; exists {
				policyTemplateCatalogErr = fmt.Errorf("duplicate policy template id %q", detail.ID)
				return
			}
			catalog.order = append(catalog.order, detail.ID)
			catalog.items[detail.ID] = detail
		}
		sort.Slice(catalog.order, func(i, j int) bool {
			left := catalog.items[catalog.order[i]]
			right := catalog.items[catalog.order[j]]
			if strings.EqualFold(left.Posture, right.Posture) {
				return left.Name < right.Name
			}
			return left.Posture < right.Posture
		})
		policyTemplateCatalogData = catalog
	})
	if policyTemplateCatalogErr != nil {
		return policyTemplateCatalog{}, policyTemplateCatalogErr
	}
	return clonePolicyTemplateCatalog(policyTemplateCatalogData), nil
}

func buildPolicyTemplateDetail(asset policyTemplateAsset) (PolicyTemplateDetail, error) {
	asset.ID = slugify(strings.TrimSpace(asset.ID))
	asset.Name = strings.TrimSpace(asset.Name)
	asset.Description = strings.TrimSpace(asset.Description)
	asset.Summary = strings.TrimSpace(asset.Summary)
	asset.Posture = firstNonEmpty(strings.TrimSpace(asset.Posture), "standard")
	asset.Category = strings.TrimSpace(asset.Category)
	asset.Tags = cleanStrings(asset.Tags)
	asset.RecommendedFor = cleanStrings(asset.RecommendedFor)
	asset.Notes = cleanStrings(asset.Notes)
	asset.PolicyYAML = strings.TrimSpace(asset.PolicyYAML)
	if asset.ID == "" {
		return PolicyTemplateDetail{}, fmt.Errorf("template id is required")
	}
	if asset.Name == "" {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q name is required", asset.ID)
	}
	if asset.Description == "" {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q description is required", asset.ID)
	}
	if asset.PolicyYAML == "" {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q policy_yaml is required", asset.ID)
	}
	validateReport, err := policy.ValidateYAML([]byte(asset.PolicyYAML), true)
	if err != nil {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q validate: %w", asset.ID, err)
	}
	if validateReport.HasErrors() {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q has %d validation errors", asset.ID, len(validateReport.Errors))
	}
	testReport, err := policy.RunBundledScenariosYAML(asset.ID, []byte(asset.PolicyYAML))
	if err != nil {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q test: %w", asset.ID, err)
	}
	if testReport.HasFailures() {
		return PolicyTemplateDetail{}, fmt.Errorf("template %q has %d scenario failures", asset.ID, testReport.Failed)
	}
	return PolicyTemplateDetail{
		PolicyTemplateSummary: PolicyTemplateSummary{
			ID:             asset.ID,
			Name:           asset.Name,
			Description:    asset.Description,
			Posture:        asset.Posture,
			Category:       asset.Category,
			Tags:           append([]string(nil), asset.Tags...),
			RecommendedFor: append([]string(nil), asset.RecommendedFor...),
			RuleCount:      validateReport.RuleCount,
			PolicyHash:     fmt.Sprintf("%x", sha256Bytes([]byte(asset.PolicyYAML))),
		},
		Summary:        firstNonEmpty(asset.Summary, asset.Description),
		Notes:          append([]string(nil), asset.Notes...),
		YAMLContent:    asset.PolicyYAML,
		ValidateReport: validateReport,
		TestReport:     testReport,
	}, nil
}

func clonePolicyTemplateCatalog(src policyTemplateCatalog) policyTemplateCatalog {
	out := policyTemplateCatalog{
		order: append([]string(nil), src.order...),
		items: make(map[string]PolicyTemplateDetail, len(src.items)),
	}
	for key, value := range src.items {
		out.items[key] = clonePolicyTemplateDetail(value)
	}
	return out
}

func clonePolicyTemplateSummary(src PolicyTemplateSummary) PolicyTemplateSummary {
	src.Tags = append([]string(nil), src.Tags...)
	src.RecommendedFor = append([]string(nil), src.RecommendedFor...)
	return src
}

func clonePolicyTemplateDetail(src PolicyTemplateDetail) PolicyTemplateDetail {
	src.PolicyTemplateSummary = clonePolicyTemplateSummary(src.PolicyTemplateSummary)
	src.Notes = append([]string(nil), src.Notes...)
	return src
}

func (c policyTemplateCatalog) List() []PolicyTemplateSummary {
	items := make([]PolicyTemplateSummary, 0, len(c.order))
	for _, id := range c.order {
		item, ok := c.items[id]
		if !ok {
			continue
		}
		items = append(items, clonePolicyTemplateSummary(item.PolicyTemplateSummary))
	}
	return items
}

func (c policyTemplateCatalog) Get(id string) (PolicyTemplateDetail, bool) {
	item, ok := c.items[slugify(strings.TrimSpace(id))]
	if !ok {
		return PolicyTemplateDetail{}, false
	}
	return clonePolicyTemplateDetail(item), true
}

func cleanStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '/':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func defaultTemplateDraftID(templateID string, now time.Time) string {
	return fmt.Sprintf("%s-%s", slugify(templateID), now.UTC().Format("20060102-150405"))
}

func (s *Server) handlePolicyTemplates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	catalog, err := loadPolicyTemplateCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, policyTemplateListResponse{GeneratedAt: s.now(), Items: catalog.List()})
}

func (s *Server) handlePolicyTemplateRoute(w http.ResponseWriter, r *http.Request) {
	suffix := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/policies/templates/"))
	if suffix == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "template route not found"})
		return
	}
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 1 && r.Method == http.MethodGet {
		s.handlePolicyTemplateDetail(w, r, parts[0])
		return
	}
	if len(parts) == 2 && strings.EqualFold(parts[1], "drafts") && r.Method == http.MethodPost {
		s.handlePolicyTemplateCreateDraft(w, r, parts[0])
		return
	}
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
}

func (s *Server) handlePolicyTemplateDetail(w http.ResponseWriter, _ *http.Request, templateID string) {
	catalog, err := loadPolicyTemplateCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	detail, ok := catalog.Get(templateID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "template not found"})
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handlePolicyTemplateCreateDraft(w http.ResponseWriter, r *http.Request, templateID string) {
	catalog, err := loadPolicyTemplateCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	detail, ok := catalog.Get(templateID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "template not found"})
		return
	}
	if !s.requireWriteLeader(w, r) {
		return
	}
	var req policyTemplateCreateDraftRequest
	if r.ContentLength > 0 {
		if err := decodeJSONBody(r, 64<<10, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	draftID := firstNonEmpty(strings.TrimSpace(req.DraftID), defaultTemplateDraftID(detail.ID, s.now()))
	draft, err := s.saveDraft(policyDraftRequest{DraftID: draftID, YAMLContent: detail.YAMLContent})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, policyTemplateDraftResponse{
		GeneratedAt: s.now(),
		Template:    clonePolicyTemplateSummary(detail.PolicyTemplateSummary),
		Draft:       draft,
	})
}
