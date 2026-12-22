package agentsessions

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const (
	maxTitleChars = 200
	maxTags       = 20
	// tagsInvalidCode is the 400 for any tag input create or ReplaceTags refuses.
	tagsInvalidCode = "AGENT_SESSION_TAGS_INVALID"
)

var tagPattern = regexp.MustCompile(`^[a-z0-9:_-]{1,64}$`)

// taskFirstLine bounds derived titles and list previews without scanning
// or copying the remainder of a long prompt.
func taskFirstLine(task string, limit int) string {
	line := strings.TrimLeftFunc(task, unicode.IsSpace)
	for i, r := range line {
		if r == '\n' || limit == 0 {
			line = line[:i]
			break
		}
		limit--
	}
	return strings.TrimSpace(line)
}

// validateTitleAndTags normalizes the create-time display title and tags
// (ADR094 D3). An empty title becomes the task's first line. Tags are unique,
// at most 20, each [a-z0-9:_-]{1,64}; a bad one is a named 400, never dropped.
func validateTitleAndTags(req *CreateRequest) error {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = taskFirstLine(req.AgentConfig.Task, maxTitleChars)
	} else if utf8.RuneCountInString(title) > maxTitleChars {
		return core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "title exceeds 200 characters", map[string]any{"field": "title"})
	}
	req.Title = title
	tags, err := normalizeTags(req.Tags)
	if err != nil {
		return err
	}
	req.Tags = tags
	return nil
}

// normalizeTags applies the tag rules shared by create and ReplaceTags: at
// most 20, each [a-z0-9:_-]{1,64}, duplicates collapsed in first-seen order.
func normalizeTags(in []string) ([]string, error) {
	if len(in) > maxTags {
		return nil, core.NewBadRequestError(tagsInvalidCode, "at most 20 tags", map[string]any{"field": "tags"})
	}
	seen := make(map[string]bool, len(in))
	tags := make([]string, 0, len(in))
	for i, tag := range in {
		if !tagPattern.MatchString(tag) {
			return nil, core.NewBadRequestError(tagsInvalidCode, fmt.Sprintf("tags[%d] must match [a-z0-9:_-]{1,64}", i), map[string]any{"field": "tags", "index": i})
		}
		if !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

// replaceTagsRequest is the REST body of PUT /v1/agent-sessions/{id}/tags,
// Devin's {"tags": [...]}. Tags is required: an empty list clears them, a
// missing key is a 400 rather than a silent clear.
type replaceTagsRequest struct {
	Tags *[]string `json:"tags"`
}

// refuseMissingTags answers a set-tags call that sent no tags list once the
// caller is authorized to set the session's tags, as ReplaceTags authorizes
// them: a caller with no access reads that refusal and its denied audit row,
// never how to shape the call (w34-routine/294).
func (s *Service) refuseMissingTags(ctx context.Context, sessionID string) error {
	if _, _, err := s.authorizeSessionAs(ctx, "agentsessions.ReplaceTags", core.RelCanOperate, sessionID); err != nil {
		return err
	}
	return errTagsRequired()
}

func errTagsRequired() error {
	return core.NewBadRequestError(tagsInvalidCode, "tags is required; send [] to clear them", map[string]any{"field": "tags"})
}
