package youtube

import (
	"strings"
	"testing"
)

func TestVideoCategoriesAndHelpers(t *testing.T) {
	if len(VideoCategories) != 32 {
		t.Fatalf("VideoCategories len = %d, want 32", len(VideoCategories))
	}

	inline := CategoryInlineHelp()
	block := CategoryHelpBlock()

	for _, c := range VideoCategories {
		wantInline := c.ID + "=" + c.Name
		if !strings.Contains(inline, wantInline) {
			t.Errorf("CategoryInlineHelp missing %q", wantInline)
		}
		if !strings.Contains(block, c.ID+" = "+c.Name) {
			t.Errorf("CategoryHelpBlock missing %q", c.ID+" = "+c.Name)
		}
	}
	if !strings.Contains(block, "22 = People & Blogs (default)") {
		t.Errorf("CategoryHelpBlock should mark default category 22")
	}
}
