package agent

import (
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestTaskSpecialistPromptSpecifiesPersistedCategory(t *testing.T) {
	for _, spec := range db.TaskSpecialists {
		prompt := taskSpecialistPrompt(spec)
		if !strings.Contains(prompt, "Use exatamente "+spec.Category+" no campo categoria") {
			t.Errorf("%s: categoria do resultado ausente no prompt", spec.Key)
		}
	}
}
